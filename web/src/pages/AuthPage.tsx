import React, { useState, useEffect, useRef } from 'react';
import { LoginForm } from '../components/LoginForm';
import { RegisterForm } from '../components/RegisterForm';
import { AuthPet } from '../components/AuthPet';
import { DesktopWorkspace } from '../components/DesktopWorkspace';
import { AntigravityParticles } from '../components/AntigravityParticles';
import { HeiyaoLogoSvg, CheckmarkSvg } from '../components/SvgIcons';
import { LoginResp, RegisterResp, UserSession } from '../types/auth';
import { getSavedSession, clearSession, SESSION_CHANGED_EVENT } from '../api/auth';
import './AuthPage.css';

type AuthMode = 'login' | 'register';

export const AuthPage: React.FC<{ returnHref?: string; initialMode?: AuthMode }> = ({
  returnHref,
  initialMode = 'login',
}) => {
  const [mode, setMode] = useState<AuthMode>(initialMode);
  const [session, setSession] = useState<UserSession | null>(null);
  const [toastNotice, setToastNotice] = useState<string | null>(null);
  const loginTab = useRef<HTMLButtonElement>(null);
  const registerTab = useRef<HTMLButtonElement>(null);

  const switchForm = (nextMode: AuthMode) => {
    setMode(nextMode);
    (nextMode === 'login' ? loginTab : registerTab).current?.focus();
  };

  useEffect(() => {
    const syncSession = () => {
      const saved = getSavedSession();
      setSession(saved);
      if (!saved) setToastNotice('请登录后继续使用');
    };
    setSession(getSavedSession());
    window.addEventListener(SESSION_CHANGED_EVENT, syncSession);
    window.addEventListener('storage', syncSession);
    return () => {
      window.removeEventListener(SESSION_CHANGED_EVENT, syncSession);
      window.removeEventListener('storage', syncSession);
    };
  }, []);

  useEffect(() => {
    if (!toastNotice) return;
    const timer = setTimeout(() => setToastNotice(null), 4000);
    return () => clearTimeout(timer);
  }, [toastNotice]);

  useEffect(() => {
    if (session && returnHref) window.location.replace(returnHref);
  }, [session, returnHref]);

  const handleLoginSuccess = (data: LoginResp) => {
    const newSession: UserSession = getSavedSession() || {
      id: data.id,
      name: data.name,
      accessToken: data.accessToken,
      accessExpire: data.accessExpire,
    };
    setSession(newSession);
    setToastNotice(`欢迎回来，${data.name}`);
  };

  const handleRegisterSuccess = (res: RegisterResp) => {
    setToastNotice(`账号已创建（编号 #${res.id}），现在可以直接登录。`);
    switchForm('login');
  };

  const handleLogout = () => {
    clearSession();
    setSession(null);
    setToastNotice('已退出登录');
  };

  if (session) {
    if (returnHref) return null;
    return (
      <DesktopWorkspace
        key={session.id}
        session={session}
        onUpdateSession={setSession}
        onLogout={handleLogout}
        notice={toastNotice}
      />
    );
  }

  const returnLink = returnHref && (
    <a className="switch-text-btn auth-return-link" href={returnHref}>返回黑曜</a>
  );

  return (
    <div className="auth-shell">
      {toastNotice && (
        <div className="toast-banner animate-slide-down" role="status">
          <CheckmarkSvg size={18} />
          <span>{toastNotice}</span>
        </div>
      )}

      {/* 左侧：纯粹留白与秩序轨道场 + 克制的会话预览 */}
      <section className="auth-stage" aria-label="黑曜简介">
        <AntigravityParticles className="auth-stage-canvas" />

        <header className="auth-stage-header">
          <div className="auth-brand">
            <HeiyaoLogoSvg size={32} />
            <span className="auth-brand-name">黑曜</span>
          </div>
        </header>

        <div className="auth-stage-body">
          <h1 className="auth-headline">
            轻盈沟通，
            <br />
            即刻抵达。
          </h1>
          <p className="auth-lead">
            面向私聊与群组协作的桌面即时通讯，消息实时送达，历史记录清晰可溯。
          </p>

          <div className="auth-preview" aria-label="界面会话示例">
            <div className="preview-row">
              <span className="preview-avatar tone-jade" aria-hidden="true">林</span>
              <div className="preview-content">
                <div className="preview-meta">
                  <strong>林序</strong>
                  <time>14:20</time>
                </div>
                <p className="preview-bubble">晚饭定在七点，方案文档我刚同步好了</p>
              </div>
            </div>

            <div className="preview-row is-mine">
              <div className="preview-content">
                <div className="preview-meta">
                  <time>14:21</time>
                  <strong>我</strong>
                </div>
                <p className="preview-bubble">收到，我收拾完这就出发</p>
              </div>
            </div>

            <div className="preview-row">
              <span className="preview-avatar tone-ochre" aria-hidden="true">群</span>
              <div className="preview-content">
                <div className="preview-meta">
                  <strong>周末徒步群</strong>
                  <span className="preview-badge">3 条新消息</span>
                </div>
                <p className="preview-bubble">路线图已发群里，明早集合记得带件防风衣</p>
              </div>
            </div>
            <p className="preview-caption">示例对话示意，登录后自动同步你的好友与群聊记录</p>
          </div>
        </div>

        <footer className="auth-stage-footer">
          <span>黑曜消息</span>
          <span>&copy; {new Date().getFullYear()}</span>
        </footer>
      </section>

      {/* 右侧：克制纸面认证面板（无嵌套外框、无模糊光晕） */}
      <main className="auth-panel" aria-label="登录与注册">
        <div className="auth-panel-inner">
          <div className="auth-mobile-brand">
            <HeiyaoLogoSvg size={28} />
            <span>黑曜</span>
          </div>

          <div className="tab-nav-bar" role="tablist" aria-label="认证方式">
            <button
              type="button"
              role="tab"
              id="auth-login-tab"
              ref={loginTab}
              aria-controls="auth-login-panel"
              aria-selected={mode === 'login'}
              className={`tab-item-btn ${mode === 'login' ? 'active' : ''}`}
              onClick={() => setMode('login')}
            >
              登录
            </button>
            <button
              type="button"
              role="tab"
              id="auth-register-tab"
              ref={registerTab}
              aria-controls="auth-register-panel"
              aria-selected={mode === 'register'}
              className={`tab-item-btn ${mode === 'register' ? 'active' : ''}`}
              onClick={() => setMode('register')}
            >
              注册
            </button>
            <div className={`tab-indicator ${mode === 'register' ? 'slide-right' : ''}`} />
          </div>

          <div className="tab-content-viewport">
            <div id="auth-login-panel" className="auth-login-panel" role="tabpanel" aria-labelledby="auth-login-tab"
              aria-hidden={mode !== 'login'}>
              <LoginForm
                onSuccess={handleLoginSuccess}
                onSwitchToRegister={() => switchForm('register')}
              />
              {returnLink}
              <div className="auth-pet-space">{mode === 'login' && <AuthPet />}</div>
            </div>
            <div id="auth-register-panel" role="tabpanel" aria-labelledby="auth-register-tab"
              aria-hidden={mode !== 'register'}>
              <RegisterForm
                onSuccess={handleRegisterSuccess}
                onSwitchToLogin={() => switchForm('login')}
              />
              {returnLink}
            </div>
          </div>
        </div>
      </main>
    </div>
  );
};
