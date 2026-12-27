"use client";

import { useState } from "react";
import { Role, ROLES, User } from "@/types";
import { api, errorMessage } from "@/lib/api";
import Avatar from "./Avatar";
import { Field, FormError } from "./Field";
import Modal from "./Modal";

interface MembersModalProps {
  users: User[];
  currentUser: User;
  onClose: () => void;
}

const EMPTY = { full_name: "", email: "", role: "OFFICER" as Role, password: "" };

export default function MembersModal({ users, currentUser, onClose }: MembersModalProps) {
  const [form, setForm] = useState(EMPTY);
  const [resetting, setResetting] = useState<User | null>(null);
  const [newPassword, setNewPassword] = useState("");
  const [removing, setRemoving] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  // The member list itself refreshes through the board's live connection.
  const run = async (action: () => Promise<void>, done: string) => {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await action();
      setNotice(done);
      return true;
    } catch (err) {
      setError(errorMessage(err));
      return false;
    } finally {
      setBusy(false);
    }
  };

  const add = async (e: React.FormEvent) => {
    e.preventDefault();
    if (await run(async () => void (await api("POST", "/users", form)), `Added ${form.full_name}.`)) setForm(EMPTY);
  };

  const reset = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!resetting) return;
    const done = `Password changed for ${resetting.full_name}.`;
    if (await run(() => api("POST", `/users/${resetting.id}/password`, { password: newPassword }), done)) {
      setResetting(null);
      setNewPassword("");
    }
  };

  const remove = async (user: User) => {
    if (removing !== user.id) {
      setRemoving(user.id);
      return;
    }
    await run(() => api("DELETE", `/users/${user.id}`), `Removed ${user.full_name}. Their tasks are now unassigned.`);
    setRemoving(null);
  };

  return (
    <Modal title="Members" onClose={onClose}>
      <ul className="mb-4 max-h-60 overflow-y-auto">
        {users.map((user) => (
          <li key={user.id} className="flex items-center gap-1 py-2">
            <Avatar user={user} size={32} />
            <div className="ml-2 min-w-0 flex-1">
              <div className="truncate text-sm font-medium">{user.full_name}</div>
              <div className="truncate text-xs text-soft">
                {ROLES.find((r) => r.id === user.role)?.label}, {user.email}
              </div>
            </div>
            {user.id !== currentUser.id && (
              <>
                <button type="button" disabled={busy} aria-label={`Reset password for ${user.full_name}`} onClick={() => setResetting(user)} className="button button-small">
                  Reset password
                </button>
                <button type="button" disabled={busy} onClick={() => remove(user)} className="button button-small button-danger">
                  {removing === user.id ? "Sure?" : "Remove"}
                </button>
              </>
            )}
          </li>
        ))}
      </ul>

      {resetting ? (
        <form onSubmit={reset} className="flex flex-col gap-4 border-t border-lane pt-5">
          <Field label={`New password for ${resetting.full_name} (10 characters or more)`}>
            <input required minLength={10} maxLength={200} autoComplete="off" value={newPassword} onChange={(e) => setNewPassword(e.target.value)} className="field" />
          </Field>
          <FormError message={error} />
          <div className="flex justify-end gap-2">
            <button type="button" onClick={() => setResetting(null)} className="button">
              Cancel
            </button>
            <button disabled={busy} className="button button-primary">
              Set password
            </button>
          </div>
        </form>
      ) : (
        <form onSubmit={add} className="flex flex-col gap-4 border-t border-lane pt-5">
          <div className="grid grid-cols-2 gap-4">
            <Field label="Name">
              <input required maxLength={100} value={form.full_name} onChange={(e) => setForm({ ...form, full_name: e.target.value })} className="field" />
            </Field>
            <Field label="Role">
              <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value as Role })} className="field">
                {ROLES.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.label}
                  </option>
                ))}
              </select>
            </Field>
          </div>
          <Field label="Email">
            <input type="email" required value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} className="field" />
          </Field>
          <Field label="Starting password (10 characters or more)">
            <input required minLength={10} maxLength={200} autoComplete="off" value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} className="field" />
          </Field>
          <FormError message={error} />
          <button disabled={busy} className="button button-primary self-end">
            Add member
          </button>
        </form>
      )}
      <p role="status" className="mt-3 text-sm text-[#2a7d4f] empty:hidden">
        {notice}
      </p>
    </Modal>
  );
}
