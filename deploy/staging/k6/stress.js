import http from 'k6/http';
import { check, sleep } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';

export const options = {
  stages: [
    { duration: '30s', target: 20 },
    { duration: '1m', target: 50 },
    { duration: '1m', target: 100 },
    { duration: '1m', target: 200 },
    { duration: '30s', target: 0 },
  ],
  thresholds: {
    http_req_duration: ['p(95)<2000'],
    http_req_failed: ['rate<0.10'],
  },
};

export default function () {
  const endpoints = [
    { url: '/api/v1/articles', weight: 4 },
    { url: '/api/v1/projects', weight: 3 },
    { url: '/api/v1/devlogs', weight: 3 },
  ];

  const totalWeight = endpoints.reduce((sum, e) => sum + e.weight, 0);
  let rand = Math.random() * totalWeight;
  let endpoint = endpoints[0].url;
  for (const e of endpoints) {
    rand -= e.weight;
    if (rand <= 0) {
      endpoint = e.url;
      break;
    }
  }

  const res = http.get(`${BASE_URL}${endpoint}`);

  check(res, {
    'status is not 5xx': (r) => r.status < 500,
  });

  sleep(0.3);
}
