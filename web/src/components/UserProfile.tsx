import React, { useState, useEffect } from 'react';
import { UserSession } from '../types/auth';
import { updateUserApi, deleteUserApi } from '../api/auth';
import { FriendApplication } from './FriendApplication';
import { ReceivedFriendApplications } from './ReceivedFriendApplications';
import { FriendsList } from './FriendsList';
import {
  UserIcon,
  PhoneIcon,
  AlertTriangleSvg,
  SpinnerSvg,
  CheckmarkSvg,
} from './SvgIcons';

interface UserProfileProps {
  profileOnly?: boolean;
  session: UserSession;
  onUpdateSession: (session: UserSession) => void;
  onLogout: () => void;
}

export const UserProfile: React.FC<UserProfileProps> = ({
  session,
  onUpdateSession,
  onLogout,
  profileOnly = false,
}) => {
  const [friendVersion, setFriendVersion] = useState(0);
  const [editName, setEditName] = useState(session.name);
  const [editPhone, setEditPhone] = useState(session.phone || '');
  const [updateLoading, setUpdateLoading] = useState(false);
  const [updateMsg, setUpdateMsg] = useState<{ type: 'success' | 'error'; text: string } | null>(
    null
  );

  const [showDeleteModal, setShowDeleteModal] = useState(false);
  const [deleteLoading, setDeleteLoading] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [timeLeft, setTimeLeft] = useState<number>(0);

  useEffect(() => {
    const calcTime = () => {
      const now = Math.floor(Date.now() / 1000);
      const remaining = Math.max(0, session.accessExpire - now);
      setTimeLeft(remaining);
      if (remaining === 0) {
        onLogout();
      }
    };

    calcTime();
    const timer = setInterval(calcTime, 1000);
    return () => clearInterval(timer);
  }, [session.accessExpire, onLogout]);

  const formatSeconds = (sec: number) => {
    const m = Math.floor(sec / 60);
    const s = sec % 60;
    return `${m}分${s < 10 ? '0' : ''}${s}秒`;
  };

  const handleUpdate = async (e: React.FormEvent) => {
    e.preventDefault();
    setUpdateMsg(null);
    setUpdateLoading(true);

    const payload: { name?: string; phone?: string } = {};
    if (editName.trim() && editName.trim() !== session.name) {
      payload.name = editName.trim();
    }
    if (editPhone.trim() && editPhone.trim() !== session.phone) {
      payload.phone = editPhone.trim();
    }

    if (Object.keys(payload).length === 0) {
      setUpdateMsg({ type: 'success', text: '资料未发生变化' });
      setUpdateLoading(false);
      return;
    }

    try {
      await updateUserApi(session.id, payload);
      const newSession: UserSession = {
        ...session,
        name: payload.name || session.name,
        phone: payload.phone || session.phone,
      };
      onUpdateSession(newSession);
      setUpdateMsg({ type: 'success', text: '个人资料已保存' });
    } catch (err: any) {
      setUpdateMsg({ type: 'error', text: err.message || '保存失败，请稍后重试' });
    } finally {
      setUpdateLoading(false);
    }
  };

  const handleDeleteAccount = async () => {
    setDeleteLoading(true);
    setDeleteError(null);
    try {
      await deleteUserApi(session.id);
      setShowDeleteModal(false);
      onLogout();
    } catch (err: any) {
      setDeleteError(err.message || '注销失败，请稍后重试');
    } finally {
      setDeleteLoading(false);
    }
  };

  return (
    <div className="user-dashboard-card">
      <div className="dashboard-header">
        <div className="avatar-badge">
          <div className="avatar-initial">{session.name.slice(0, 1).toUpperCase()}</div>
          <span className="online-indicator" title="已登录" />
        </div>
        <div className="user-meta">
          <h2 className="user-name">{session.name}</h2>
          <div className="user-subtags">
            <span className="tag-id">用户 ID {session.id}</span>
            <span className="tag-token">会话剩余 {formatSeconds(timeLeft)}</span>
          </div>
        </div>
        <button type="button" className="action-btn-outline logout-action" onClick={onLogout}>
          退出登录
        </button>
      </div>

      {!profileOnly && (
        <>
          <FriendApplication userId={session.id} />
          <ReceivedFriendApplications
            key={session.id}
            userId={session.id}
            onHandled={() => setFriendVersion(value => value + 1)}
          />
          <FriendsList key={`friends-${session.id}`} userId={session.id} refreshVersion={friendVersion} />
        </>
      )}

      <div className="dashboard-section">
        <h3 className="section-title">基本资料</h3>
        <p className="section-desc">可以单独修改昵称或手机号，未填写项保持原样。</p>

        {updateMsg && (
          <div
            className={`form-alert ${
              updateMsg.type === 'success' ? 'success-alert' : 'error-alert animate-shake'
            }`}
            role={updateMsg.type === 'success' ? 'status' : 'alert'}
          >
            {updateMsg.type === 'success' ? <CheckmarkSvg size={18} /> : <span className="alert-dot" />}
            <span>{updateMsg.text}</span>
          </div>
        )}

        <form onSubmit={handleUpdate} className="update-grid-form">
          <div className="form-field">
            <label className="field-label" htmlFor="edit-name">
              昵称
            </label>
            <div className="input-wrapper">
              <span className="input-icon">
                <UserIcon />
              </span>
              <input
                id="edit-name"
                type="text"
                className="field-input"
                placeholder="输入新昵称"
                value={editName}
                onChange={(e) => setEditName(e.target.value)}
                disabled={updateLoading}
              />
            </div>
          </div>

          <div className="form-field">
            <label className="field-label" htmlFor="edit-phone">
              手机号
            </label>
            <div className="input-wrapper">
              <span className="input-icon">
                <PhoneIcon />
              </span>
              <input
                id="edit-phone"
                type="tel"
                className="field-input"
                placeholder="输入新手机号"
                value={editPhone}
                onChange={(e) => setEditPhone(e.target.value)}
                disabled={updateLoading}
              />
            </div>
          </div>

          <button type="submit" className="glow-submit-btn update-btn" disabled={updateLoading}>
            {updateLoading ? (
              <span className="btn-content-loading">
                <SpinnerSvg size={16} /> 正在保存…
              </span>
            ) : (
              '保存资料'
            )}
          </button>
        </form>
      </div>

      <div className="dashboard-section danger-zone">
        <div className="danger-row">
          <div>
            <div className="danger-title">注销账号</div>
            <div className="danger-desc">永久删除当前账号，操作完成后不可恢复。</div>
          </div>
          <button
            type="button"
            className="danger-btn"
            onClick={() => setShowDeleteModal(true)}
          >
            注销账号
          </button>
        </div>
      </div>

      {showDeleteModal && (
        <div className="modal-backdrop">
          <div className="modal-card animate-scale-up" role="alertdialog" aria-labelledby="delete-modal-title">
            <div className="modal-icon-center">
              <AlertTriangleSvg size={40} />
            </div>
            <h3 id="delete-modal-title" className="modal-title">确定注销当前账号？</h3>
            <p className="modal-text">
              账号 <strong>{session.name}</strong>（ID {session.id}）删除后将立即退出登录，且无法恢复。
            </p>

            {deleteError && (
              <div className="form-alert error-alert animate-shake" role="alert">
                <span className="alert-dot" />
                <span>{deleteError}</span>
              </div>
            )}

            <div className="modal-actions">
              <button
                type="button"
                className="modal-cancel-btn"
                onClick={() => setShowDeleteModal(false)}
                disabled={deleteLoading}
              >
                取消
              </button>
              <button
                type="button"
                className="modal-confirm-delete-btn"
                onClick={handleDeleteAccount}
                disabled={deleteLoading}
              >
                {deleteLoading ? (
                  <span className="btn-content-loading">
                    <SpinnerSvg size={16} /> 注销中…
                  </span>
                ) : (
                  '确认注销'
                )}
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
