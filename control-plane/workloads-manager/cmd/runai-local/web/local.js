// SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

const byId = (id) => document.getElementById(id);

async function request(path, options) {
  const response = await fetch(path, options);
  const data = await response.json();
  if (!response.ok) throw new Error(data[0]?.message || `HTTP ${response.status}`);
  return data;
}

async function refresh() {
  try {
    const { workloads } = await request('/api/v1/workloads');
    const rows = workloads.map((job) => {
      const row = document.createElement('tr');
      for (const value of [job.name, job.phase, job.schedulerName]) {
        row.insertCell().textContent = value;
      }
      row.cells[1].title = job.phaseMessage || '';
      const remove = document.createElement('button');
      remove.type = 'button';
      remove.textContent = '删除';
      remove.setAttribute('aria-label', `删除 ${job.name}`);
      remove.addEventListener('click', async () => {
        if (!window.confirm(`删除 ${job.name}？`)) return;
        remove.disabled = true;
        try {
          await request(`/api/v2/workloads/${job.id}`, { method: 'DELETE' });
          await refresh();
        } catch (error) {
          byId('list-error').textContent = error.message;
        } finally {
          remove.disabled = false;
        }
      });
      row.insertCell().append(remove);
      return row;
    });
    byId('workloads').replaceChildren(...rows);
    byId('empty').hidden = rows.length !== 0;
    byId('list-error').textContent = '';
  } catch (error) {
    byId('list-error').textContent = error.message;
  }
}

byId('submit').addEventListener('submit', async (event) => {
  event.preventDefault();
  const button = event.submitter;
  button.disabled = true;
  byId('feedback').textContent = '正在提交…';
  try {
    const yaml = new TextEncoder().encode(byId('manifest').value);
    const manifestBase64Encoded = btoa(Array.from(yaml, (byte) => String.fromCharCode(byte)).join(''));
    const { metadata } = await request('/api/v2/workloads', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ metadata: {}, manifestBase64Encoded }),
    });
    byId('feedback').textContent = `已提交 ${metadata.name}`;
    await refresh();
  } catch (error) {
    byId('feedback').textContent = error.message;
  } finally {
    button.disabled = false;
  }
});

request('/api/local/config').then(({ namespace, scheduler, queue }) => {
  byId('config').textContent = [namespace, scheduler, queue].filter(Boolean).join(' · ');
}).catch((error) => { byId('config').textContent = error.message; });
refresh();
setInterval(refresh, 3000);
