import { render, fireEvent, waitFor } from '@solidjs/testing-library';
import { expect, test, vi, afterEach } from 'vitest';

import Home from '../routes/index';

afterEach(() => vi.unstubAllGlobals());

test('loads, creates, completes and filters shared tasks', async () => {
  const tasks: object[] = [];
  const api = vi.fn(async (url: string, options: RequestInit) => {
    if (url === '/api/lists') return Response.json([]);
    if (options.method === 'POST') {
      tasks.push({
        id: 'abc',
        completed: false,
        subtasks: [],
        ...JSON.parse(String(options.body)),
      });
      return Response.json(tasks[0], { status: 201 });
    }
    if (options.method === 'PUT') {
      Object.assign(tasks[0], JSON.parse(String(options.body)));
      return Response.json(tasks[0]);
    }
    return Response.json({
      tasks,
      total: tasks.length,
      completed: 0,
      next_cursor: '',
    });
  });
  vi.stubGlobal('fetch', api);
  const ui = render(() => <Home />);
  await ui.findByText('No tasks in this view');
  const input = ui.getByLabelText('New task') as HTMLInputElement;
  input.value = 'Pack';
  fireEvent.submit(input.form!);
  fireEvent.click(await ui.findByLabelText('Complete Pack'));
  await waitFor(() => expect(ui.getByLabelText('Complete Pack')).toBeChecked());
  fireEvent.click(ui.getByText('Completed'));
  await waitFor(() =>
    expect(api).toHaveBeenCalledWith('/api/tasks?limit=50&completed=true', expect.anything()),
  );
});

test('recovers from a failed load and restores a task from Trash', async () => {
  const api = vi.fn(async (url: string, options: RequestInit) => {
    if (url === '/api/lists') return Response.json([]);
    if (options.method === 'POST') return new Response(null, { status: 204 });
    const tasks = url.includes('trash=true')
      ? [{ id: 'abc', title: 'Pack', completed: false, subtasks: [] }]
      : [];
    return Response.json({ tasks, total: tasks.length, completed: 0, next_cursor: '' });
  });
  api.mockRejectedValueOnce(new Error('offline'));
  vi.stubGlobal('fetch', api);
  const ui = render(() => <Home />);
  await ui.findByRole('alert');
  fireEvent.click(ui.getByLabelText('Refresh tasks'));
  await ui.findByText('No tasks in this view');
  fireEvent.click(ui.getByRole('button', { name: 'Trash' }));
  fireEvent.click(await ui.findByText('Restore'));
  await waitFor(() =>
    expect(api).toHaveBeenCalledWith(
      '/api/tasks/abc/restore',
      expect.objectContaining({ method: 'POST' }),
    ),
  );
});

test('counts open tasks across pages and updates after completion', async () => {
  let completed = false;
  const task = {
    id: 'a',
    title: 'Late task',
    completed: false,
    due_date: '2001-01-01',
    subtasks: [],
  };
  vi.stubGlobal('fetch', async (url: string, options: RequestInit) => {
    if (url === '/api/lists') return Response.json([]);
    if (options.method === 'PUT') {
      completed = true;
      return Response.json({ ...task, completed });
    }
    const open = url.includes('completed=false');
    const second = url.includes('cursor=next');
    const tasks = second && !completed ? [task] : [];
    return Response.json({
      tasks,
      total: tasks.length,
      completed: 0,
      next_cursor: open && !second ? 'next' : '',
    });
  });
  const ui = render(() => <Home />);
  await ui.findByText('No tasks in this view');
  fireEvent.click(await ui.findByRole('button', { name: /Today *1/ }));
  fireEvent.click(await ui.findByLabelText('Complete Late task'));
  await ui.findByRole('button', { name: /Overdue *0/ });
  await ui.findByText('No tasks in this view');
});
