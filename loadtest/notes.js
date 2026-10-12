// Нагрузочный тест smart-notes API (Sber500 audit, 10 RPS).
//
// Запуск:
//   k6 run -e BASE_URL=https://smartnotes.dev.myartifact.ru \
//          -e TOKEN=<jwt из мини-аппа> \
//          -e RPS=10 -e DURATION=3m loadtest/notes.js
//
// Что делает: 3 стадии — вход в список заметок, создание заметки,
// чтение списка + графа. Отчёт — stdout + summary.json.
import http from 'k6/http';
import { check, sleep } from 'k6';
import { Trend, Counter, Rate } from 'k6/metrics';

const BASE = __ENV.BASE_URL || 'http://localhost:8080';
const TOKEN = __ENV.TOKEN || '';
const RPS = Number(__ENV.RPS || 10);
const DURATION = __ENV.DURATION || '3m';

export const options = {
  scenarios: {
    constant_rps: {
      executor: 'constant-arrival-rate',
      rate: RPS,
      timeUnit: '1s',
      duration: DURATION,
      preAllocatedVUs: Math.max(10, RPS * 2),
      maxVUs: RPS * 10,
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<2000'],
  },
};

const created = new Trend('note_create_ms');
const notesList = new Trend('notes_list_ms');
const errors = new Counter('app_errors');
const okRate = new Rate('scenario_ok');

const headers = {
  'Content-Type': 'application/json',
  Authorization: `Bearer ${TOKEN}`,
};

export default function () {
  // Список заметок
  let res = http.get(`${BASE}/api/v1/notes`, { headers });
  notesList.add(res.timings.duration);
  const listOk = check(res, { 'list 200': (r) => r.status === 200 });
  if (!listOk) errors.add(1);

  // Создание заметки
  res = http.post(
    `${BASE}/api/v1/notes`,
    JSON.stringify({ text: `loadtest note ${__ITER}`, fileIDs: [] }),
    { headers },
  );
  created.add(res.timings.duration);
  const createOk = check(res, { 'create 200': (r) => r.status === 200 });
  if (!createOk) errors.add(1);

  // Граф пользователя
  res = http.get(`${BASE}/api/v1/entities`, { headers });
  check(res, { 'entities 200': (r) => r.status === 200 });
  if (res.status !== 200) errors.add(1);

  okRate.add(listOk && createOk);
  sleep(0.5);
}
