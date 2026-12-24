<script lang="ts">
  import type { Theme } from './theme';

  interface Props {
    checkingAuth: boolean;
    loggingIn: boolean;
    error: string;
    theme: Theme;
    onToggleTheme: () => void;
    onLogin: (username: string, password: string) => void;
  }

  let {
    checkingAuth,
    loggingIn,
    error,
    theme,
    onToggleTheme,
    onLogin,
  }: Props = $props();

  let username = $state('');
  let password = $state('');
  let showPassword = $state(false);

  function handleSubmit(event: SubmitEvent) {
    event.preventDefault();
    if (!username.trim() || !password) return;
    onLogin(username.trim(), password);
  }
</script>

<div class="login-stage">
  <div class="login-bg-grid" aria-hidden="true"></div>

  <div class="login-topbar">
    <button
      type="button"
      class="icon-btn"
      onclick={onToggleTheme}
      aria-label={theme === 'light' ? 'Switch to dark theme' : 'Switch to light theme'}
      title={theme === 'light' ? 'Switch to dark theme' : 'Switch to light theme'}
    >
      {#if theme === 'light'}
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z" />
        </svg>
      {:else}
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41" />
        </svg>
      {/if}
    </button>
  </div>

  <div class="login-center">
    {#if checkingAuth}
      <div class="login-card checking">
        <div class="brand-emblem">
          <svg viewBox="0 0 64 64" aria-hidden="true">
            <rect width="64" height="64" rx="14" fill="#0f1117" />
            <path d="M16 18l16 28 16-28" fill="none" stroke="#3b82f6" stroke-width="7" stroke-linecap="round" stroke-linejoin="round" />
            <path d="M25 22l3 8 4-8 4 8 3-8" fill="none" stroke="#ef4444" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </div>
        <div class="checking-text">Verifying session...</div>
      </div>
    {:else}
      <form class="login-card" onsubmit={handleSubmit}>
        <div class="login-brand">
          <div class="brand-emblem">
            <svg viewBox="0 0 64 64" aria-hidden="true">
              <rect width="64" height="64" rx="14" fill="#0f1117" />
              <path d="M16 18l16 28 16-28" fill="none" stroke="#3b82f6" stroke-width="7" stroke-linecap="round" stroke-linejoin="round" />
              <path d="M25 22l3 8 4-8 4 8 3-8" fill="none" stroke="#ef4444" stroke-width="3" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </div>
          <div>
            <h1>vmpire</h1>
            <p>Virtual Machine Control Plane</p>
          </div>
        </div>

        {#if error}
          <div class="alert-banner error" role="alert">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="12" cy="12" r="10" />
              <line x1="12" y1="8" x2="12" y2="12" />
              <line x1="12" y1="16" x2="12.01" y2="16" />
            </svg>
            <span>{error}</span>
          </div>
        {/if}

        <div class="login-fields">
          <label class="field">
            <span class="field-label">Username</span>
            <input
              bind:value={username}
              type="text"
              autocomplete="username"
              placeholder="admin"
              required
              disabled={loggingIn}
            />
          </label>

          <div class="field">
            <label for="login-password" class="field-label">Password</label>
            <div class="password-wrap">
              <input
                id="login-password"
                bind:value={password}
                type={showPassword ? 'text' : 'password'}
                autocomplete="current-password"
                placeholder="••••••••"
                required
                disabled={loggingIn}
              />
              <button
                type="button"
                class="icon-btn sm subtle pw-toggle"
                onclick={() => (showPassword = !showPassword)}
                aria-label={showPassword ? 'Hide password' : 'Show password'}
                title={showPassword ? 'Hide password' : 'Show password'}
                tabindex="-1"
              >
                {#if showPassword}
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94" />
                    <path d="M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19" />
                    <line x1="1" y1="1" x2="23" y2="23" />
                  </svg>
                {:else}
                  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" />
                    <circle cx="12" cy="12" r="3" />
                  </svg>
                {/if}
              </button>
            </div>
          </div>
        </div>

        <button type="submit" class="btn-primary submit-btn" disabled={loggingIn}>
          {#if loggingIn}
            <span>Authenticating...</span>
          {:else}
            <span>Sign in</span>
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <line x1="5" y1="12" x2="19" y2="12" />
              <polyline points="12 5 19 12 12 19" />
            </svg>
          {/if}
        </button>
      </form>
    {/if}
  </div>
</div>

<style>
  .login-stage {
    min-height: 100vh;
    display: flex;
    flex-direction: column;
    position: relative;
    overflow: hidden;
    background: radial-gradient(circle at 50% 0%, var(--blue-soft), transparent 52%), var(--bg);
  }

  .login-bg-grid {
    position: absolute;
    inset: 0;
    background-image:
      linear-gradient(to right, color-mix(in srgb, var(--border) 35%, transparent) 1px, transparent 1px),
      linear-gradient(to bottom, color-mix(in srgb, var(--border) 35%, transparent) 1px, transparent 1px);
    background-size: 40px 40px;
    mask-image: radial-gradient(circle at 50% 35%, black, transparent 75%);
    pointer-events: none;
  }

  .login-topbar {
    position: relative;
    z-index: 2;
    display: flex;
    justify-content: flex-end;
    padding: 18px 24px;
  }

  .login-center {
    position: relative;
    z-index: 2;
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 20px 16px 64px;
  }

  .login-card {
    width: 100%;
    max-width: 380px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius-lg);
    padding: 28px;
    box-shadow: var(--shadow-lg);
    display: flex;
    flex-direction: column;
    gap: 20px;
  }

  .login-card.checking {
    align-items: center;
    justify-content: center;
    padding: 40px 28px;
    gap: 14px;
  }

  .checking-text {
    color: var(--muted);
    font-size: 13px;
  }

  .login-brand {
    display: flex;
    align-items: center;
    gap: 13px;
  }

  .brand-emblem {
    width: 42px;
    height: 42px;
    border-radius: 11px;
    border: 1px solid var(--border);
    overflow: hidden;
    flex-shrink: 0;
    box-shadow: var(--shadow-sm);
  }

  .brand-emblem svg {
    width: 100%;
    height: 100%;
    display: block;
  }

  .login-brand h1 {
    margin: 0;
    font-size: 19px;
    font-weight: 700;
    letter-spacing: -0.02em;
  }

  .login-brand p {
    margin: 2px 0 0;
    font-size: 12.5px;
    color: var(--muted);
  }

  .login-fields {
    display: flex;
    flex-direction: column;
    gap: 14px;
  }

  .password-wrap {
    position: relative;
    display: flex;
    align-items: center;
  }

  .password-wrap input {
    padding-right: 36px;
  }

  .pw-toggle {
    position: absolute;
    right: 6px;
  }

  .submit-btn {
    width: 100%;
    padding: 9px 14px;
    font-size: 13.5px;
    font-weight: 600;
    margin-top: 2px;
  }
</style>
