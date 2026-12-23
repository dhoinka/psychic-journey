import { expect, test } from 'vitest';

import type { Task } from '../api';
import { smartViews } from './smartViews';

test('uses seven future calendar days and sorts priorities within each date', () => {
  function task(id: string, due_date?: string, priority?: string): Task {
    return { id, title: id, due_date, priority, completed: false, subtasks: [], list_id: '' };
  }
  const views = smartViews(
    [
      task('low', '2026-12-30', 'low'),
      task('late', '2026-12-29'),
      task('high', '2026-12-30', 'high'),
      task('last', '2027-01-06'),
      task('tomorrow', '2026-12-31'),
      task('outside', '2027-01-07'),
      task('undated', undefined, 'high'),
      { ...task('done', '2026-12-29', 'high'), completed: true },
    ],
    '2026-12-30',
  );
  expect(views.Today.map((t) => t.id)).toEqual(['late', 'high', 'low']);
  expect(views.Overdue.map((t) => t.id)).toEqual(['late']);
  expect(views.Upcoming.map((t) => t.id)).toEqual(['tomorrow', 'last']);
  expect(views['High Priority'].map((t) => t.id)).toEqual(['high', 'undated']);
});
