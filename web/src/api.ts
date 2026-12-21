export type List = { id: string; name: string; archived: boolean };
export type Item = { id: string; title: string; completed: boolean };
export type Task = Item & {
  list_id: string;
  priority?: string;
  due_date?: string;
  subtasks: Item[];
};
export type Page = {
  tasks: Task[];
  total: number;
  completed: number;
  next_cursor: string;
};

export async function request<T = void>(path: string, method = 'GET', body?: object): Promise<T> {
  const response = await fetch('/api/' + path, {
    method,
    headers: body && { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    cache: 'no-store',
  });
  if (!response.ok) throw new Error(`Request failed (${response.status}).`);
  if (response.status === 204) return undefined as T;
  return response.json();
}
