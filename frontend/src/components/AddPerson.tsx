"use client";

import { useState } from "react";
import { Plus } from "lucide-react";
import { Person } from "@/types";
import { api, errorMessage } from "@/lib/api";

interface AddPersonProps {
  onAdded: (person: Person) => void;
  className?: string;
}

/** A button that turns into a name box. Enter adds the name, Escape cancels. */
export default function AddPerson({ onAdded, className = "" }: AddPersonProps) {
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const close = () => {
    setEditing(false);
    setName("");
    setError("");
  };

  const add = async () => {
    if (busy) return;
    if (!name.trim()) return close();
    setBusy(true);
    setError("");
    try {
      onAdded(await api<Person>("POST", "/people", { name }));
      close();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };

  if (!editing) {
    return (
      <button
        type="button"
        onClick={() => setEditing(true)}
        className={`flex h-9 items-center gap-1.5 rounded-full px-3 text-sm font-medium text-soft transition-colors hover:bg-lane hover:text-ink ${className}`}
      >
        <Plus size={16} aria-hidden />
        Add name
      </button>
    );
  }

  // Not a form, because this also appears inside the task form.
  return (
    <div className={className}>
      <div className="flex items-center gap-1">
        <input
          autoFocus
          aria-label="Name"
          placeholder="Name"
          maxLength={50}
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              add();
            } else if (e.key === "Escape") {
              e.preventDefault();
              e.stopPropagation();
              close();
            }
          }}
          className="h-9 w-32 rounded-full border border-tide bg-white px-3.5 text-sm focus:outline-none"
        />
        <button type="button" disabled={busy} onClick={add} className="button button-small text-tide">
          Add
        </button>
      </div>
      {error && (
        <p role="alert" className="mt-1 px-3 text-xs text-coral">
          {error}
        </p>
      )}
    </div>
  );
}
