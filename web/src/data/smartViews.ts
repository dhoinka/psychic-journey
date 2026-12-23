import { request, type Page, type Task } from '../api';

export const views = ['Today', 'Upcoming', 'Overdue', 'High Priority'] as const;
export type View = (typeof views)[number];

export function localDate(date = new Date()) {
  return [
    String(date.getFullYear()).padStart(4, '0'),
    ...[date.getMonth() + 1, date.getDate()].map((n) => String(n).padStart(2, '0')),
  ].join('-');
}

const order = ['high', 'medium', 'low', ''];

export function smartViews(tasks: Task[], today: string): Record<View, Task[]> {
  const end = new Date(today + 'T12:00:00');
  end.setDate(end.getDate() + 7);
  const through = localDate(end);
  const open = tasks
    .filter((task) => !task.completed)
    .sort(
      (a, b) =>
        (a.due_date || '9999-12-32').localeCompare(b.due_date || '9999-12-32') ||
        order.indexOf(a.priority || '') - order.indexOf(b.priority || ''),
    );
  return {
    Today: open.filter((t) => t.due_date && t.due_date <= today),
    Upcoming: open.filter((t) => t.due_date && t.due_date > today && t.due_date <= through),
    Overdue: open.filter((t) => t.due_date && t.due_date < today),
    'High Priority': open.filter((t) => t.priority === 'high'),
  };
}

export async function loadOpenTasks() {
  const params = new URLSearchParams({ limit: '100', completed: 'false' });
  const tasks = new Map<string, Task>();
  while (true) {
    const page = await request<Page>('tasks?' + params);
    for (const task of page.tasks) tasks.set(task.id, task);
    if (!page.next_cursor) return [...tasks.values()];
    params.set('cursor', page.next_cursor);
  }
}
