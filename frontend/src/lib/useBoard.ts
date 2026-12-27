import { useCallback, useEffect, useRef, useState } from "react";
import { Task, User } from "@/types";
import { api, ApiError, openSocket } from "./api";

type BoardEvent =
  | { event: "TASK_CREATED" | "TASK_UPDATED"; data: Task }
  | { event: "TASK_DELETED"; data: { id: string } }
  | { event: "USERS_CHANGED"; data: null };

const MAX_RETRY_DELAY = 15_000;

/** Adds or replaces a task, ignoring anything older than what we have. */
function withTask(tasks: Task[], task: Task) {
  const existing = tasks.find((t) => t.id === task.id);
  if (!existing) return [task, ...tasks];
  if (existing.version >= task.version) return tasks;
  return tasks.map((t) => (t.id === task.id ? task : t));
}

/**
 * Keeps tasks and members in step with the server. After a dropped connection
 * it reconnects and reloads everything, so missed changes are picked up.
 */
export function useBoard(onSignedOut: () => void) {
  const [tasks, setTasks] = useState<Task[]>([]);
  const [users, setUsers] = useState<User[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [connected, setConnected] = useState(false);
  const deleted = useRef(new Set<string>());

  const saveTask = useCallback((task: Task) => {
    if (!deleted.current.has(task.id)) setTasks((prev) => withTask(prev, task));
  }, []);

  const removeTask = useCallback((id: string) => {
    deleted.current.add(id);
    setTasks((prev) => prev.filter((t) => t.id !== id));
  }, []);

  useEffect(() => {
    let stopped = false;
    let socket: WebSocket | undefined;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let delay = 1000;

    const connect = () => {
      const ws = openSocket();
      socket = ws;
      // Changes that arrive while the board is loading wait until it has loaded.
      let waiting: BoardEvent[] | null = [];

      const load = async () => {
        waiting ??= [];
        const [newTasks, newUsers] = await Promise.all([
          api<Task[]>("GET", "/tasks"),
          api<User[]>("GET", "/users"),
        ]);
        if (stopped || socket !== ws) return;
        setTasks(newTasks.filter((t) => !deleted.current.has(t.id)));
        setUsers(newUsers);
        setLoaded(true);
        setConnected(true);
        delay = 1000;
        const events = waiting ?? [];
        waiting = null;
        events.forEach(apply);
      };

      const apply = (e: BoardEvent) => {
        if (e.event === "TASK_DELETED") removeTask(e.data.id);
        else if (e.event === "USERS_CHANGED") load().catch(() => ws.close());
        else saveTask(e.data);
      };

      ws.onopen = () => load().catch(() => ws.close());
      ws.onmessage = (message) => {
        const e = JSON.parse(message.data) as BoardEvent;
        if (waiting) waiting.push(e);
        else apply(e);
      };
      ws.onclose = async () => {
        if (stopped) return;
        setConnected(false);
        try {
          await api("GET", "/me");
        } catch (err) {
          if (err instanceof ApiError && err.status === 401) {
            if (!stopped) onSignedOut();
            return;
          }
        }
        if (stopped) return;
        retry = setTimeout(connect, delay);
        delay = Math.min(delay * 2, MAX_RETRY_DELAY);
      };
    };

    connect();
    return () => {
      stopped = true;
      clearTimeout(retry);
      socket?.close();
    };
  }, [onSignedOut, removeTask, saveTask]);

  return { tasks, users, loaded, connected, saveTask, removeTask };
}
