import React, { useState } from 'react';
import { registerApi } from '../api/auth';
import { RegisterResp } from '../types/auth';
import {
  UserIcon,
  PhoneIcon,
  LockIcon,
  EyeOpenIcon,
  EyeCloseIcon,
  SpinnerSvg,
} from './SvgIcons';

interface RegisterFormProps {
  onSuccess: (data: RegisterResp) => void;
  onSwitchToLogin: () => void;
}

export const RegisterForm: React.FC<RegisterFormProps> = ({ onSuccess, onSwitchToLogin }) => {
  const [name, setName] = useState('');
  const [phone, setPhone] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setErrorMsg(null);

    const cleanName = name.trim();
    const cleanPhone = phone.trim();

    if (!cleanName) {
      setErrorMsg('请输入昵称');
      return;
    }
    if (!cleanPhone) {
      setErrorMsg('请输入手机号');
      return;
    }
    if (!password) {
      setErrorMsg('请设置密码');
      return;
    }
    if (/[ \t\r\n]/.test(password)) {
      setErrorMsg('密码不能包含空格或换行符');
      return;
    }
    if (new TextEncoder().encode(password).length > 72) {
      setErrorMsg('密码不能超过 72 字节，中文通常占 3 字节');
      return;
    }
    if (password !== confirmPassword) {
      setErrorMsg('两次输入的密码不一致');
      return;
    }

    setLoading(true);
    try {
      const res = await registerApi({
        name: cleanName,
        phone: cleanPhone,
        password,
      });
      setName('');
      setPhone('');
      setPassword('');
      setConfirmPassword('');
      setShowPassword(false);
      onSuccess(res);
    } catch (err: any) {
      setErrorMsg(err.message || '注册失败，请检查手机号是否已注册');
    } finally {
      setLoading(false);
    }
  };

  return (
    <form className="auth-form-card" onSubmit={handleSubmit} noValidate>
      <div className="form-header">
        <h2 className="form-title">创建账号</h2>
        <p className="form-subtitle">填写基本信息，开始添加好友与聊天</p>
      </div>

      {errorMsg && (
        <div className="form-alert error-alert animate-shake" role="alert">
          <span className="alert-dot" />
          <span>{errorMsg}</span>
        </div>
      )}

      <div className="form-field">
        <label className="field-label" htmlFor="reg-name">
          昵称
        </label>
        <div className="input-wrapper">
          <span className="input-icon">
            <UserIcon />
          </span>
          <input
            id="reg-name"
            type="text"
            className="field-input"
            placeholder="例如：林序"
            value={name}
            onChange={(e) => setName(e.target.value)}
            disabled={loading}
          />
        </div>
      </div>

      <div className="form-field">
        <label className="field-label" htmlFor="reg-phone">
          手机号
        </label>
        <div className="input-wrapper">
          <span className="input-icon">
            <PhoneIcon />
          </span>
          <input
            id="reg-phone"
            type="tel"
            className="field-input"
            placeholder="11 位手机号码"
            value={phone}
            onChange={(e) => setPhone(e.target.value)}
            disabled={loading}
          />
        </div>
      </div>

      <div className="form-field">
        <label className="field-label" htmlFor="reg-password">
          密码
        </label>
        <div className="input-wrapper">
          <span className="input-icon">
            <LockIcon />
          </span>
          <input
            id="reg-password"
            type={showPassword ? 'text' : 'password'}
            className="field-input has-action"
            placeholder="不含空格，最多 72 字节"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            disabled={loading}
            autoComplete="new-password"
          />
          <button
            type="button"
            className="password-toggle-btn"
            onClick={() => setShowPassword(!showPassword)}
            aria-label={showPassword ? '隐藏密码' : '显示密码'}
          >
            {showPassword ? <EyeCloseIcon /> : <EyeOpenIcon />}
          </button>
        </div>
      </div>

      <div className="form-field">
        <label className="field-label" htmlFor="reg-confirm">
          确认密码
        </label>
        <div className="input-wrapper">
          <span className="input-icon">
            <LockIcon />
          </span>
          <input
            id="reg-confirm"
            type={showPassword ? 'text' : 'password'}
            className="field-input"
            placeholder="再次输入密码"
            value={confirmPassword}
            onChange={(e) => setConfirmPassword(e.target.value)}
            disabled={loading}
            autoComplete="new-password"
          />
        </div>
      </div>

      <button type="submit" className="glow-submit-btn" disabled={loading}>
        {loading ? (
          <span className="btn-content-loading">
            <SpinnerSvg size={17} />
            <span>正在创建…</span>
          </span>
        ) : (
          <span>创建账号</span>
        )}
      </button>

      <div className="form-switch-prompt">
        <span>已有账号？</span>
        <button type="button" className="switch-text-btn" onClick={onSwitchToLogin}>
          返回登录
        </button>
      </div>
    </form>
  );
};
