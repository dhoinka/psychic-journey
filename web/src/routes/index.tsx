import { createMemo, createSignal, For, onSettled, Show } from 'solid-js';

import { request, type List, type Page, type Task } from '../api';
import { views, type View, smartViews, localDate, loadOpenTasks } from '../data/smartViews';

const empty: Page = { tasks: [], total: 0, completed: 0, next_cursor: '' };
const filters = ['All', 'Open', 'Completed', 'Scheduled', 'Trash'];
const priorities = ['low', 'medium', 'high'];
const priorityColors: Record<string, string> = {
  low: '#4caf50',
  medium: '#ff9800',
  high: '#f44336',
};

export default function Home() {
  const [lists, setLists] = createSignal<List[]>([]);
  const [page, setPage] = createSignal(empty);
  const [list, setList] = createSignal('');
  const [filter, setFilter] = createSignal('All');
  const [priority, setPriority] = createSignal('');
  const [query, setQuery] = createSignal('');
  const [busy, setBusy] = createSignal(true);
  const [error, setError] = createSignal('');
  const [editing, setEditing] = createSignal('');
  const selected = () => lists().find((l) => l.id === list());
  const trash = () => filter() === 'Trash';

  const [view, setView] = createSignal<View>();
  const [today, setToday] = createSignal(localDate());
  const [openTasks, setOpenTasks] = createSignal<Task[]>();
  const groupsByView = createMemo(() => smartViews(openTasks() ?? [], today()));
  const visible = createMemo(() => {
    const name = view();
    if (!name) return page().tasks;
    const search = query().toLowerCase();
    return groupsByView()[name].filter(
      (t) => t.title.toLowerCase().includes(search) && (!priority() || t.priority === priority()),
    );
  });
  let revision = 0;
  async function updateViews() {
    const current = ++revision;
    try {
      const tasks = await loadOpenTasks();
      if (current === revision) setOpenTasks(tasks);
    } catch {
      if (current === revision) setOpenTasks(undefined);
    }
  }

  async function load(more = false, refreshViews = false) {
    // Let Solid commit filter changes from the current event before reading them.
    await Promise.resolve();
    setBusy(true);
    setError('');
    setToday(localDate());
    const refresh = refreshViews || !openTasks();
    if (view()) {
      if (refresh) await updateViews();
      if (!openTasks()) setError('Could not load Smart Views. Refresh to try again.');
      setBusy(false);
      return;
    }
    const previous = page();
    if (!more) setPage(empty);
    const params = new URLSearchParams({ limit: '50' });
    if (more) params.set('cursor', previous.next_cursor);
    if (list()) params.set('list_id', list());
    if (query()) params.set('q', query());
    if (priority()) params.set('priority', priority());
    if (trash()) params.set('trash', 'true');
    if (filter() === 'Scheduled') params.set('scheduled', 'true');
    if (['Open', 'Completed'].includes(filter()))
      params.set('completed', String(filter() === 'Completed'));
    try {
      const [groups, result] = await Promise.all([
        request<List[]>('lists'),
        request<Page>('tasks?' + params),
      ]);
      setLists(groups);
      if (refresh) {
        setOpenTasks(undefined);
        void updateViews();
      }
      setPage(more ? { ...result, tasks: previous.tasks.concat(result.tasks) } : result);
    } catch {
      setError('Could not load tasks. Check your connection and refresh.');
    } finally {
      setBusy(false);
    }
  }
  onSettled(() => {
    void load();
    const timer = window.setInterval(() => setToday(localDate()), 30000);
    return () => window.clearInterval(timer);
  });

  async function change(path: string, method: string, body?: object, done?: () => void) {
    setBusy(true);
    setError('');
    try {
      const result = await request<List | undefined>(path, method, body);
      if (path === 'lists' && result) setList(result.id);
      done?.();
    } catch {
      setError('Could not confirm the change. Refresh to check before trying again.');
      setBusy(false);
      return;
    }
    await load(false, true);
  }

  function nameList(group?: List) {
    const name = window.prompt(group ? 'Rename list' : 'New list name', group?.name)?.trim();
    if (name)
      void change(group ? 'lists/' + group.id : 'lists', group ? 'PATCH' : 'POST', { name });
  }

  function remove(task: Task) {
    const permanent = trash();
    if (
      permanent &&
      !confirm('Permanently delete “' + task.title + '” and its subtasks for everyone?')
    )
      return;
    void change('tasks/' + task.id + (permanent ? '/permanent' : ''), 'DELETE');
  }

  return (
    <main>
      <header>
        <strong>
          <span class="inline-grid size-[34px] place-items-center rounded-[12px] bg-[#15675a] text-white">
            ✓
          </span>{' '}
          Journey
        </strong>
        <button onClick={() => load(false, true)} disabled={busy()} aria-label="Refresh tasks">
          ↻ Refresh
        </button>
      </header>
      <div class="workspace">
        <nav class="smart" aria-label="Smart Views">
          <h2>Smart Views</h2>
          <For each={views}>
            {(name) => (
              <button
                disabled={busy()}
                aria-pressed={view() === name ? 'true' : 'false'}
                onClick={() => {
                  setView(name);
                  setList('');
                  setFilter('All');
                  setPriority('');
                  setQuery('');
                  setEditing('');
                  void load();
                }}
              >
                <span>{name}</span>
                <span>{openTasks() ? groupsByView()[name].length : '–'}</span>
              </button>
            )}
          </For>
          <Show when={view()}>
            <button
              disabled={busy()}
              onClick={() => {
                setView(undefined);
                setQuery('');
                setPriority('');
                void load();
              }}
            >
              ← All tasks
            </button>
          </Show>
        </nav>
        <div class="content">
          <section class="banner">
            <h1>{view() || (trash() ? 'Trash' : selected()?.name || 'All tasks')}</h1>
            <div>
              {busy()
                ? 'Loading…'
                : error()
                  ? 'Shared tasks'
                  : view()
                    ? visible().length + ' open'
                    : page().completed + ' of ' + page().total + ' completed'}
            </div>
            <Show when={!view()}>
              <progress aria-label="Completion" max={page().total || 1} value={page().completed} />
            </Show>
          </section>
          <Show when={error()}>
            <p role="alert">{error()}</p>
          </Show>
          <fieldset disabled={busy()}>
            <div class="tools">
              <Show when={!view()}>
                <select
                  aria-label="View list"
                  value={list()}
                  onChange={(e) => {
                    setList(e.currentTarget.value);
                    void load();
                  }}
                >
                  <option value="">All lists</option>
                  <For each={lists()}>
                    {(l) => (
                      <option value={l.id} selected={l.id === list()}>
                        {l.name}
                        {l.archived ? ' (archived)' : ''}
                      </option>
                    )}
                  </For>
                </select>
                <button onClick={() => nameList()}>＋ New list</button>
                <Show when={selected()}>
                  {(group) => (
                    <>
                      <button onClick={() => nameList(group())}>Rename</button>
                      <button
                        onClick={() =>
                          change('lists/' + list(), 'PATCH', { archived: !group().archived }, () =>
                            setList(''),
                          )
                        }
                      >
                        {group().archived ? 'Restore list' : 'Archive'}
                      </button>
                    </>
                  )}
                </Show>
              </Show>
              <form
                class="search"
                onSubmit={(e) => {
                  e.preventDefault();
                  setQuery(String(new FormData(e.currentTarget).get('q')).trim());
                  void load();
                }}
              >
                <input
                  type="search"
                  value={query()}
                  name="q"
                  placeholder="Search tasks"
                  aria-label="Search tasks"
                  onInput={(e) => {
                    if (!e.currentTarget.value && query()) {
                      setQuery('');
                      void load();
                    }
                  }}
                />
                <button>Search</button>
              </form>
            </div>
            <Show when={!trash() && !view()}>
              <form
                class="add"
                onSubmit={(e) => {
                  e.preventDefault();
                  const form = e.currentTarget;
                  const values = new FormData(form);
                  const title = String(values.get('title')).trim();
                  if (title)
                    void change(
                      'tasks',
                      'POST',
                      {
                        title,
                        list_id: list(),
                        priority: values.get('priority') || undefined,
                        due_date: values.get('date') || undefined,
                      },
                      () => {
                        form.reset();
                        setFilter('All');
                      },
                    );
                }}
              >
                <input
                  required
                  name="title"
                  placeholder="What needs doing?"
                  aria-label="New task"
                />
                <select name="priority" aria-label="Priority">
                  <option value="">No priority</option>
                  <For each={priorities}>{(p) => <option value={p}>{p}</option>}</For>
                </select>
                <input type="date" name="date" aria-label="Due date" />
                <button class="primary">＋ Add task</button>
              </form>
            </Show>
            <Show when={!view()}>
              <nav>
                <For each={filters}>
                  {(name) => (
                    <button
                      aria-pressed={name === filter() ? 'true' : 'false'}
                      onClick={() => {
                        setFilter(name);
                        void load();
                      }}
                    >
                      {name}
                    </button>
                  )}
                </For>
              </nav>
            </Show>
            <Show when={view() !== 'High Priority'}>
              <nav class="priority-filter">
                <button
                  aria-pressed={priority() === '' ? 'true' : 'false'}
                  onClick={() => {
                    setPriority('');
                    void load();
                  }}
                >
                  Any priority
                </button>
                <For each={priorities}>
                  {(p) => (
                    <button
                      aria-pressed={priority() === p ? 'true' : 'false'}
                      onClick={() => {
                        setPriority(p);
                        void load();
                      }}
                      style={{ color: priorityColors[p] }}
                    >
                      {p}
                    </button>
                  )}
                </For>
              </nav>
            </Show>
            <Show when={!visible().length && !busy() && !error()}>
              <p class="empty">{trash() ? 'No tasks in Trash' : 'No tasks in this view'}</p>
            </Show>
            <For each={visible()}>
              {(task, index) => {
                const path = 'tasks/' + task.id;
                const group = () => lists().find((l) => l.id === task.list_id);
                return (
                  <>
                    <Show
                      when={
                        view() === 'Upcoming' && task.due_date !== visible()[index() - 1]?.due_date
                      }
                    >
                      <h2 class="day">
                        {new Date(task.due_date! + 'T12:00:00').toLocaleDateString(undefined, {
                          weekday: 'long',
                          month: 'short',
                          day: 'numeric',
                        })}
                      </h2>
                    </Show>
                    <article>
                      <div class="row">
                        <Show when={!trash()}>
                          <input
                            type="checkbox"
                            checked={task.completed}
                            aria-label={'Complete ' + task.title}
                            onChange={(e) => {
                              e.currentTarget.checked = task.completed;
                              void change(path, 'PUT', {
                                title: task.title,
                                completed: !task.completed,
                              });
                            }}
                          />
                        </Show>
                        <div class="summary">
                          <span class={{ done: task.completed }}>{task.title}</span>
                          <Show when={task.priority}>
                            <span
                              class="priority-badge"
                              style={{ background: priorityColors[task.priority!] }}
                            >
                              {task.priority}
                            </span>
                          </Show>
                          <Show when={view() && task.due_date && task.due_date < today()}>
                            <small class="danger">Overdue</small>
                          </Show>
                          <small>
                            {[
                              group()?.name,
                              task.due_date,
                              task.subtasks.length
                                ? task.subtasks.filter((s) => s.completed).length +
                                  '/' +
                                  task.subtasks.length +
                                  ' subtasks'
                                : '',
                            ]
                              .filter(Boolean)
                              .join(' · ')}
                          </small>
                        </div>
                        <Show
                          when={!trash()}
                          fallback={
                            <button onClick={() => change(path + '/restore', 'POST')}>
                              Restore
                            </button>
                          }
                        >
                          <button onClick={() => setEditing(editing() === task.id ? '' : task.id)}>
                            {editing() === task.id ? 'Close' : 'Edit'}
                          </button>
                        </Show>
                        <button class="danger" onClick={() => remove(task)}>
                          {trash() ? 'Delete forever' : 'Trash'}
                        </button>
                      </div>
                      <Show when={!trash() && editing() === task.id}>
                        <form
                          class="row"
                          onSubmit={(e) => {
                            e.preventDefault();
                            const data = Object.fromEntries(new FormData(e.currentTarget));
                            const title = String(data.title).trim();
                            if (title)
                              void change(
                                path,
                                'PUT',
                                { ...data, title, completed: task.completed },
                                () => setEditing(''),
                              );
                          }}
                        >
                          <input required name="title" aria-label="Task title" value={task.title} />
                          <select name="priority" aria-label="Edit priority">
                            <option value="" selected={!task.priority}>
                              No priority
                            </option>
                            <For each={priorities}>
                              {(p) => (
                                <option value={p} selected={task.priority === p}>
                                  {p}
                                </option>
                              )}
                            </For>
                          </select>
                          <input
                            type="date"
                            name="due_date"
                            aria-label="Edit due date"
                            value={task.due_date || ''}
                          />
                          <select name="list_id" aria-label="Move to list">
                            <option value="">Unassigned</option>
                            <For each={lists()}>
                              {(l) => (
                                <option selected={l.id === task.list_id} value={l.id}>
                                  {l.name}
                                </option>
                              )}
                            </For>
                          </select>
                          <button class="primary">Save</button>
                        </form>
                        <b>Subtasks</b>
                        <For each={task.subtasks}>
                          {(s) => {
                            const url = path + '/subtasks/' + s.id;
                            return (
                              <div class="row">
                                <input
                                  type="checkbox"
                                  aria-label={'Complete ' + s.title}
                                  checked={s.completed}
                                  onChange={(e) => {
                                    e.currentTarget.checked = s.completed;
                                    void change(url, 'PATCH', {
                                      completed: !s.completed,
                                    });
                                  }}
                                />
                                <span class="summary">{s.title}</span>
                                <button
                                  onClick={() => {
                                    const title = prompt('Rename subtask', s.title)?.trim();
                                    if (title) void change(url, 'PATCH', { title });
                                  }}
                                >
                                  Rename
                                </button>
                                <button
                                  class="danger"
                                  onClick={() =>
                                    confirm('Remove this subtask?') && change(url, 'DELETE')
                                  }
                                >
                                  Remove
                                </button>
                              </div>
                            );
                          }}
                        </For>
                        <form
                          class="row"
                          onSubmit={(e) => {
                            e.preventDefault();
                            const title = String(new FormData(e.currentTarget).get('title')).trim();
                            if (title) void change(path + '/subtasks', 'POST', { title });
                          }}
                        >
                          <input
                            required
                            name="title"
                            placeholder="New subtask"
                            aria-label="New subtask"
                          />
                          <button>Add subtask</button>
                        </form>
                      </Show>
                    </article>
                  </>
                );
              }}
            </For>
            <Show when={!view() && page().next_cursor}>
              <button onClick={() => load(true)}>Load more</button>
            </Show>
          </fieldset>
        </div>
      </div>
    </main>
  );
}
