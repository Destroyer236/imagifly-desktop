import { api } from './api.js';
import * as UI from './ui.js';
import { icon } from './icons.js';

// 上游 Turnstile token 绑定 widget hostname。桌面主界面运行在 loopback，
// 因此验证 iframe 必须由 WebView2 虚拟域名映射提供在 imagifly.net 源下。
export const TURNSTILE_BRIDGE_ORIGIN = 'https://imagifly.net';
const TURNSTILE_FALLBACK_SITE_KEY = '0x4AAAAAAEdrghTf6LbwHZcV';

// Cloudflare Turnstile token 有效期 300 秒；留出余量，超过该年龄视为过期，不再复用。
const TOKEN_MAX_AGE_MS = 280000;
// 弹窗等待一枚新 token 的最长时间；Cloudflare 挑战实测约 8 秒，留足余量。
const TOKEN_WAIT_MS = 30000;

const state = {
  gate: null,
  slot: null,
  iframe: null,
  scrim: null,
  dialog: null,
  hint: null,
  hintSpin: null,
  hintText: null,
  errorEl: null,
  siteKey: '',
  ready: false,
  token: '',
  tokenAt: 0,
  waiters: new Set(),
  active: null, // { resolve, reject }，安全验证弹窗等待期间持有
  verifying: false,
  errorText: '',
  escHandler: null,
  reloadTimer: 0,
  reloadAttempts: 0,
  needsReset: false,
  prewarmTimer: 0,
  prewarmRetries: 0,
};

function bridgeURL(siteKey, nonce) {
  const params = new URLSearchParams({
    parent: location.origin,
    siteKey: siteKey || TURNSTILE_FALLBACK_SITE_KEY,
    nonce: String(nonce),
    persistent: '1',
  });
  return `${TURNSTILE_BRIDGE_ORIGIN}/turnstile.html?${params}`;
}

function takeFreshToken() {
  if (!state.token) return '';
  if (Date.now() - state.tokenAt > TOKEN_MAX_AGE_MS) {
    // 过了本地保鲜期：丢弃，并让 widget 重新生成（Turnstile 自身约 300 秒才自动刷新）。
    state.token = '';
    state.tokenAt = 0;
    state.needsReset = true;
    return '';
  }
  const token = state.token;
  // Token 一次性：交给调用方后立刻从缓存移除，避免被二次提交。
  state.token = '';
  state.tokenAt = 0;
  return token;
}

function updateHint() {
  if (!state.hint) return;
  let text = '';
  if (state.active) {
    if (state.verifying) text = '正在确认验证结果…';
    else if (!state.errorText) text = '正在完成人机验证…';
  }
  if (state.hintText) state.hintText.textContent = text;
  state.hint.hidden = !text;
  if (state.errorEl) {
    state.errorEl.textContent = state.errorText || '';
    state.errorEl.hidden = !state.errorText;
  }
}

function setError(text) {
  state.errorText = text || '';
  updateHint();
}

function ensureGate() {
  if (state.gate) return;
  const gate = document.createElement('div');
  gate.className = 'ts-gate';
  gate.setAttribute('aria-hidden', 'true');
  gate.innerHTML = `
    <div class="scrim"></div>
    <div class="dialog-wrap">
      <div class="dialog narrow" role="dialog" aria-modal="true" aria-label="安全验证">
        <div class="dialog-head">
          <div>
            <div class="t">安全验证</div>
            <div class="s">上游要求完成人机验证，验证通过后会自动继续生成</div>
          </div>
          <button type="button" class="icon-btn x" data-ts="close" aria-label="关闭">${icon('close', 22)}</button>
        </div>
        <div class="dialog-body">
          <div class="ts-stage">
            <div class="ts-frame-slot"></div>
            <div class="ts-hint" role="status" hidden>
              <span class="ts-spin" aria-hidden="true"></span><span class="ts-hint-text"></span>
            </div>
          </div>
          <div class="ts-error" role="alert" hidden></div>
        </div>
        <div class="dialog-actions">
          <button type="button" class="btn text" data-ts="cancel">取消生成</button>
        </div>
      </div>
    </div>`;
  document.body.appendChild(gate);

  state.gate = gate;
  state.scrim = gate.querySelector('.scrim');
  state.dialog = gate.querySelector('.dialog');
  state.slot = gate.querySelector('.ts-frame-slot');
  state.hint = gate.querySelector('.ts-hint');
  state.hintText = gate.querySelector('.ts-hint-text');
  state.errorEl = gate.querySelector('.ts-error');

  gate.querySelectorAll('[data-ts="close"], [data-ts="cancel"]').forEach((btn) => {
    btn.addEventListener('click', () => finishActive(new Error('已取消人机验证')));
  });
  updateHint();
}

function openGate() {
  ensureGate();
  state.gate.classList.add('open');
  state.gate.setAttribute('aria-hidden', 'false');
  requestAnimationFrame(() => {
    state.scrim?.classList.add('show');
    state.dialog?.classList.add('show');
  });
  if (!state.escHandler) {
    state.escHandler = (e) => {
      if (e.key === 'Escape' && state.active) finishActive(new Error('已取消人机验证'));
    };
    document.addEventListener('keydown', state.escHandler);
  }
}

function closeGate() {
  if (state.escHandler) {
    document.removeEventListener('keydown', state.escHandler);
    state.escHandler = null;
  }
  if (!state.gate) return;
  state.gate.classList.remove('open');
  state.gate.setAttribute('aria-hidden', 'true');
  state.scrim?.classList.remove('show');
  state.dialog?.classList.remove('show');
  state.errorText = '';
  updateHint();
}

function flushWaiters() {
  for (const waiter of [...state.waiters]) {
    state.waiters.delete(waiter);
    clearTimeout(waiter.timer);
    waiter.resolve(takeFreshToken());
  }
}

function rejectWaiters(error) {
  for (const waiter of [...state.waiters]) {
    state.waiters.delete(waiter);
    clearTimeout(waiter.timer);
    waiter.reject(error);
  }
}

function waitForToken(timeoutMs) {
  const ready = takeFreshToken();
  if (ready) return Promise.resolve(ready);
  return new Promise((resolve, reject) => {
    const waiter = { resolve, reject, timer: 0 };
    waiter.timer = setTimeout(() => {
      state.waiters.delete(waiter);
      reject(new Error('人机验证超时，请重试'));
    }, timeoutMs);
    state.waiters.add(waiter);
  });
}

window.addEventListener('message', (event) => {
  if (event.origin !== TURNSTILE_BRIDGE_ORIGIN) return;
  if (!state.iframe || event.source !== state.iframe.contentWindow) return;
  const data = event.data;
  if (!data || data.source !== 'imagifly-turnstile-bridge') return;

  if (data.type === 'ready') {
    state.ready = true;
    state.reloadAttempts = 0;
    return;
  }
  if (data.type === 'token' && data.token) {
    state.ready = true;
    state.token = data.token;
    state.tokenAt = Date.now();
    if (state.active && !state.verifying) setError('');
    flushWaiters();
    return;
  }
  if (data.type === 'error') {
    // 脚本加载失败或 render 抛错：弹窗可见时自动重建一次桥页，仍失败则明确报错。
    state.ready = false;
    if (!state.active) return;
    state.reloadAttempts += 1;
    if (state.reloadAttempts <= 2) {
      setError('');
      clearTimeout(state.reloadTimer);
      state.reloadTimer = setTimeout(() => {
        if (state.active) reloadKeeperBridge();
      }, 800);
    } else {
      const err = new Error('验证组件加载失败，请检查网络后重试');
      if (state.waiters.size) rejectWaiters(err);
      else finishActive(err);
    }
    return;
  }
  // widget-error / expired：Turnstile 会自动重试并重新回调 token，这里无需处理。
});

function reloadKeeperBridge() {
  if (!state.iframe) return;
  state.ready = false;
  state.token = '';
  state.tokenAt = 0;
  state.needsReset = false;
  state.iframe.src = bridgeURL(state.siteKey, Date.now());
}

function resetKeeperWidget() {
  state.token = '';
  state.tokenAt = 0;
  state.needsReset = false;
  try {
    state.iframe?.contentWindow?.postMessage(
      { source: 'imagifly-turnstile-parent', type: 'reset' },
      TURNSTILE_BRIDGE_ORIGIN,
    );
  } catch {}
}

function startKeeper(siteKey) {
  const key = siteKey || TURNSTILE_FALLBACK_SITE_KEY;
  if (state.iframe) {
    if (state.siteKey === key) return;
    state.siteKey = key;
    reloadKeeperBridge();
    return;
  }
  state.siteKey = key;
  state.reloadAttempts = 0;
  ensureGate();
  const iframe = document.createElement('iframe');
  iframe.title = 'Cloudflare 人机验证';
  iframe.setAttribute('allow', 'cross-origin-isolated');
  iframe.setAttribute('referrerpolicy', 'origin');
  iframe.src = bridgeURL(key, Date.now());
  state.iframe = iframe;
  state.slot.appendChild(iframe);
}

function teardownKeeper() {
  clearTimeout(state.reloadTimer);
  state.reloadTimer = 0;
  rejectWaiters(new Error('已取消人机验证'));
  if (state.iframe) {
    try { state.iframe.src = 'about:blank'; } catch {}
    state.iframe.remove();
  }
  state.iframe = null;
  state.ready = false;
  state.token = '';
  state.tokenAt = 0;
  state.siteKey = '';
  state.reloadAttempts = 0;
  state.needsReset = false;
  if (state.gate) state.gate.remove();
  state.gate = null;
  state.slot = null;
  state.scrim = null;
  state.dialog = null;
  state.hint = null;
  state.hintText = null;
  state.errorEl = null;
}

function verifyUpstream(token, submissionId) {
  return api('/local/generations/turnstile', {
    method: 'POST',
    body: { token, submissionId },
  });
}

// 验证通过后：若上游仍要求验证，就立刻预生成下一枚 token；否则马上释放
// 隐藏的 Turnstile iframe——跨域 iframe 会常驻额外的 WebView2 渲染进程，白占内存。
function onVerified() {
  api('/local/generations/turnstile').then((status) => {
    if (!state.iframe) return;
    if (status?.required) resetKeeperWidget();
    else teardownKeeper();
  }).catch(() => {
    // 无法确认状态时保守释放组件，下次需要验证时再按需启动。
    teardownKeeper();
  });
}

function finishActive(error) {
  const active = state.active;
  if (!active) return;
  state.active = null;
  state.verifying = false;
  rejectWaiters(new Error('已取消人机验证'));
  closeGate();
  if (error) active.reject(error);
  else active.resolve(true);
}

async function runInteractive(submissionId) {
  let lastError = null;
  for (let attempt = 0; attempt < 2; attempt++) {
    let token;
    try {
      token = await waitForToken(TOKEN_WAIT_MS);
    } catch (err) {
      if (!state.active) return;
      finishActive(err);
      return;
    }
    if (!state.active) return;

    state.verifying = true;
    updateHint();
    try {
      await verifyUpstream(token, submissionId);
      finishActive(null);
      onVerified();
      return;
    } catch (err) {
      if (!state.active) return;
      state.verifying = false;
      lastError = err;
      const message = UI.extractError(err).message || '验证未通过';
      setError(attempt < 1 ? `${message}，正在重试…` : message);
      // Token 一次性：无论何种原因失败都要重新生成，再自动重试一次。
      resetKeeperWidget();
    }
  }
  finishActive(lastError || new Error('安全验证未通过，请重试'));
}

function interactiveVerify(submissionId, siteKey) {
  startKeeper(siteKey);
  if (state.active) return Promise.reject(new Error('正在进行安全验证，请稍候'));
  return new Promise((resolve, reject) => {
    state.active = { resolve, reject };
    state.reloadAttempts = 0;
    openGate();
    // 缓存 token 过期时让 widget 立即重新挑战，而不是干等它自然刷新。
    if (state.needsReset && state.ready) resetKeeperWidget();
    runInteractive(submissionId).catch((err) => finishActive(err));
  });
}

/**
 * 应用启动 / 登录后调用：若上游要求人机验证，就在后台预热 Turnstile 组件并提前拿好 token。
 * 用户真正点击生成时通常直接命中缓存 token，无需等验证窗口加载。
 */
export async function prewarmTurnstile() {
  clearTimeout(state.prewarmTimer);
  state.prewarmTimer = 0;
  try {
    const status = await api('/local/generations/turnstile');
    state.prewarmRetries = 0;
    // 只有上游当前确实要求验证时才启动隐藏 iframe 预热；不需要验证时保持零额外进程。
    if (status?.required) startKeeper(status.siteKey || TURNSTILE_FALLBACK_SITE_KEY);
  } catch {
    // 启动瞬间网络抖动：稍后自动重试几次，仍失败则由生成前流程兜底。
    if (state.prewarmRetries < 2) {
      state.prewarmRetries += 1;
      state.prewarmTimer = setTimeout(() => { prewarmTurnstile(); }, 4000);
    }
  }
}

/** 退出登录 / 会话失效时调用，释放后台验证组件。 */
export function stopTurnstile() {
  clearTimeout(state.prewarmTimer);
  state.prewarmTimer = 0;
  state.prewarmRetries = 0;
  if (state.active) finishActive(new Error('已取消人机验证'));
  teardownKeeper();
}

/**
 * 生成前确保已通过人机验证。
 * - 状态接口说不需要验证且非强制：返回 false。
 * - 后台预热已有新鲜 token：直接向上游确认（一次往返），不弹窗。
 * - 否则才展示安全验证弹窗，等待新 token 并自动重试。
 */
export async function ensureTurnstile(submissionId, { force = false, statusPromise = null } = {}) {
  let status = null;
  if (statusPromise) {
    try { status = await statusPromise; } catch { status = null; }
  } else {
    try { status = await api('/local/generations/turnstile'); } catch { status = null; }
  }
  if (!force) {
    // 状态接口异常时不提前阻断；生成接口仍会返回明确错误。
    if (!status || !status.required) {
      // 已经不需要验证（例如刚验证通过）：释放后台验证 iframe，避免常驻渲染进程。
      if (state.iframe && !state.active) teardownKeeper();
      return false;
    }
  }
  const siteKey = status?.siteKey || TURNSTILE_FALLBACK_SITE_KEY;
  startKeeper(siteKey);

  const cached = takeFreshToken();
  if (cached) {
    try {
      await verifyUpstream(cached, submissionId);
      onVerified();
      return true;
    } catch {
      // Token 过期 / 已被使用 / 上游拒绝：重新生成，转入弹窗流程。
      resetKeeperWidget();
    }
  }
  return interactiveVerify(submissionId, siteKey);
}