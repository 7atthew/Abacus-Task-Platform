export const STATUSES = [
  { id: "BACKLOG", label: "Backlog" },
  { id: "TODO", label: "To Do" },
  { id: "IN_PROGRESS", label: "In Progress" },
  { id: "REVIEW", label: "Review" },
  { id: "DONE", label: "Done" },
] as const;

export const PRIORITIES = [
  { id: "LOW", label: "Low" },
  { id: "MEDIUM", label: "Medium" },
  { id: "HIGH", label: "High" },
  { id: "URGENT", label: "Urgent" },
] as const;

export type TaskStatus = (typeof STATUSES)[number]["id"];
export type TaskPriority = (typeof PRIORITIES)[number]["id"];

export interface Person {
  id: string;
  name: string;
  colour: number;
}

export interface TaskDraft {
  title: string;
  description: string;
  status: TaskStatus;
  priority: TaskPriority;
  assignee_id: string | null;
  due_date: string | null; // YYYY-MM-DD
}

export interface Task extends TaskDraft {
  id: string;
  version: number;
  updated_at: string;
}
