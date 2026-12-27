"use client";

import { useState } from "react";
import { api, errorMessage } from "@/lib/api";
import { Field, FormError } from "./Field";
import Modal from "./Modal";

export default function PasswordModal({ onClose }: { onClose: () => void }) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api("POST", "/me/password", { current, new: next });
      onClose();
    } catch (err) {
      setError(errorMessage(err));
      setBusy(false);
    }
  };

  return (
    <Modal title="Change password" onClose={onClose}>
      <form onSubmit={submit} className="flex flex-col gap-4">
        <Field label="Current password">
          <input type="password" required autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} className="field" />
        </Field>
        <Field label="New password (10 characters or more)">
          <input type="password" required minLength={10} maxLength={200} autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} className="field" />
        </Field>
        <FormError message={error} />
        <div className="flex justify-end gap-2">
          <button type="button" onClick={onClose} className="button">
            Cancel
          </button>
          <button disabled={busy} className="button button-primary">
            Change password
          </button>
        </div>
      </form>
    </Modal>
  );
}
