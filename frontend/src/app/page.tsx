"use client";

import { useCallback, useEffect, useState } from "react";
import Board from "@/components/Board";
import LoginForm from "@/components/LoginForm";
import { api, ApiError, errorMessage } from "@/lib/api";
import { User } from "@/types";

export default function Page() {
  // undefined while we check for an existing session, null when logged out.
  const [user, setUser] = useState<User | null | undefined>(undefined);
  const [error, setError] = useState("");
  const signOut = useCallback(() => setUser(null), []);

  useEffect(() => {
    api<User>("GET", "/me")
      .then(setUser)
      .catch((err) => {
        if (err instanceof ApiError && err.status === 401) setUser(null);
        else setError(errorMessage(err));
      });
  }, []);

  if (user) return <Board key={user.id} user={user} onSignedOut={signOut} />;
  if (user === null) return <LoginForm onLogin={setUser} />;
  return (
    <main className="p-8 text-sm text-slate-400">
      {error || "Loading..."}
      {error && (
        <button onClick={() => window.location.reload()} className="button">
          Try again
        </button>
      )}
    </main>
  );
}
