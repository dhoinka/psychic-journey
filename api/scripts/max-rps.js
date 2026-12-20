import http from 'k6/http';

const baseURL = (__ENV.BASE_URL || 'http://localhost:8080').replace(/\/+$/, '');
const rates = (__ENV.RATES || '10,25,50,100,150').split(',').map(Number);
const duration = Number(__ENV.STEP_SECONDS || 30);
const maxVUs = Number(__ENV.MAX_VUS || 200);
const maxP95 = Number(__ENV.MAX_P95_MS || 500);
const workload = __ENV.WORKLOAD || 'read';
const requestTimeout = 5;
const drainSeconds = requestTimeout + 1;
const jsonHeaders = { 'Content-Type': 'application/json' };
const ok = http.expectedStatuses(200);

if (rates.some((rate, index) => !Number.isSafeInteger(rate) || rate <= (rates[index - 1] || 0))
    || !Number.isSafeInteger(duration) || duration < 1
    || !Number.isSafeInteger(maxVUs) || maxVUs < 1
    || !Number.isFinite(maxP95) || maxP95 <= 0
    || !['read', 'list'].includes(workload)) {
  throw new Error('Use increasing positive integer RATES, positive STEP_SECONDS, MAX_VUS and MAX_P95_MS, and WORKLOAD=read or list.');
}

export const options = {
  discardResponseBodies: true,
  scenarios: {},
  thresholds: {},
};

for (const [index, rate] of rates.entries()) {
  const name = `rps_${rate}`;
  const tag = `{scenario:${name}}`;
  options.scenarios[name] = {
    executor: 'constant-arrival-rate',
    rate,
    timeUnit: '1s',
    duration: `${duration}s`,
    startTime: `${index * (duration + drainSeconds)}s`,
    gracefulStop: `${drainSeconds}s`,
    preAllocatedVUs: Math.min(maxVUs, Math.ceil(rate * maxP95 / 1000) + 2),
    maxVUs,
  };
  options.thresholds[`http_reqs${tag}`] = [`count>=${Math.ceil(rate * duration * 0.99)}`];
  options.thresholds[`http_req_duration${tag}`] = [`p(95)<=${maxP95}`];
  options.thresholds[`http_req_failed${tag}`] = ['rate<0.01'];
  options.thresholds[`dropped_iterations${tag}`] = ['count==0'];
}

export function setup() {
  if (workload === 'list') return { path: '/tasks' };

  const response = http.post(
    `${baseURL}/tasks`,
    JSON.stringify({ title: 'k6 max RPS test', completed: false }),
    { headers: jsonHeaders, responseType: 'text', redirects: 0, timeout: '10s' },
  );
  if (response.status !== 201) {
    throw new Error(`Could not create test task: HTTP ${response.status} ${response.error || ''}`);
  }
  const id = response.json('id');
  if (typeof id !== 'string' || !id) throw new Error('Test task response has no ID');
  return { path: `/tasks/${encodeURIComponent(id)}` };
}

export default function ({ path }) {
  http.get(`${baseURL}${path}`, {
    tags: { name: workload === 'read' ? 'GET /tasks/:id' : 'GET /tasks' },
    responseCallback: ok,
    redirects: 0,
    timeout: `${requestTimeout}s`,
  });
}

export function teardown({ path }) {
  if (workload === 'list') return;

  const response = http.del(`${baseURL}${path}`, null, { redirects: 0, timeout: '10s' });
  if (response.status !== 204) {
    throw new Error(`Cleanup failed: DELETE ${baseURL}${path} returned HTTP ${response.status}`);
  }
}

export function handleSummary({ metrics }) {
  let best = null;
  const lines = ['Target req/s | Actual req/s | p95 (ms) | Failed | Dropped | Result'];

  for (const rate of rates) {
    const tag = `{scenario:rps_${rate}}`;
    const requests = metrics[`http_reqs${tag}`]?.values.count || 0;
    const p95 = metrics[`http_req_duration${tag}`]?.values['p(95)'];
    const failed = metrics[`http_req_failed${tag}`]?.values.rate;
    const dropped = metrics[`dropped_iterations${tag}`]?.values.count || 0;
    const passed = requests >= Math.ceil(rate * duration * 0.99)
      && p95 <= maxP95 && failed < 0.01 && dropped === 0;

    if (passed) best = rate;
    lines.push([
      rate, (requests / duration).toFixed(1), p95?.toFixed(1) ?? '—',
      failed === undefined ? '—' : `${(failed * 100).toFixed(2)}%`,
      dropped, passed ? 'PASS' : 'FAIL',
    ].join(' | '));
  }

  lines.push(best === null
    ? 'No tested rate met the limits.'
    : `Highest passing target: ${best} req/s.`);
  return { stdout: `\n${lines.join('\n')}\n` };
}
