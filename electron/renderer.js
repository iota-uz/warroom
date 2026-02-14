// War Room — Electron renderer

const MODEL_COLORS = {
  deepseek: '#5fafff',
  kimi: '#5fd7d7',
  gpt: '#87d787',
  opus: '#d7afff',
  gemini: '#ffd787',
  grok: '#ff875f',
};

const ROUND_NAMES = ['RESEARCH', 'PITCH', 'CHALLENGE', 'CONVERGENCE', 'SYNTHESIS', 'FINAL VOTE'];
const PRESETS = [
  { id: 'strategy', name: 'Strategy' },
  { id: 'creative', name: 'Creative' },
  { id: 'lifestyle', name: 'Lifestyle' },
  { id: 'polymarket', name: 'Polymarket' },
];

// --- State ---

let ws = null;
let state = null;
let selectedPreset = 'strategy';
let cheapMode = false;
let noDiscovery = false;
let connected = false;
let askData = null; // pending ask_user data
let askSelections = {}; // { questionIndex: { selected: Set, custom: '' } }
let serverInfo = null;
let needsAPIKey = false;
let needsTopic = false;
let started = false;

const app = document.getElementById('app');

// --- WebSocket ---

async function connect() {
  const port = await window.warroom.getServerPort();
  if (!port) {
    renderError('Could not start the warroom-server. Run "just build-server" first.');
    return;
  }

  ws = new WebSocket(`ws://127.0.0.1:${port}/ws`);

  ws.onopen = () => {
    connected = true;
    render();
  };

  ws.onmessage = (event) => {
    const msg = JSON.parse(event.data);
    handleServerMessage(msg);
  };

  ws.onclose = () => {
    connected = false;
    render();
  };

  ws.onerror = () => {
    connected = false;
  };
}

function send(msg) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify(msg));
  }
}

// --- Message handlers ---

function handleServerMessage(msg) {
  switch (msg.type) {
    case 'hello':
      serverInfo = msg.data;
      render();
      break;
    case 'state':
      state = msg.data;
      askData = null; // clear ask if we got a new state
      render();
      break;
    case 'need_api_key':
      needsAPIKey = true;
      render();
      break;
    case 'api_key_stored':
      needsAPIKey = false;
      render();
      break;
    case 'need_topic':
      needsTopic = true;
      render();
      break;
    case 'ask_user':
      askData = msg.data;
      askSelections = {};
      if (askData && askData.questions) {
        askData.questions.forEach((_, i) => {
          askSelections[i] = { selected: new Set(), custom: '' };
        });
      }
      render();
      break;
    case 'error':
      console.error('Server error:', msg.data);
      break;
  }
}

// --- Render ---

function render() {
  if (!connected) {
    app.innerHTML = renderConnecting();
    return;
  }

  if (!started) {
    app.innerHTML = renderStartScreen();
    attachStartListeners();
    return;
  }

  if (needsAPIKey) {
    app.innerHTML = renderAPIKeyScreen();
    attachAPIKeyListeners();
    return;
  }

  if (needsTopic && (!state || !state.topic)) {
    app.innerHTML = renderTopicScreen();
    attachTopicListeners();
    return;
  }

  if (state && state.phase === 'error') {
    app.innerHTML = renderErrorView();
    return;
  }

  // Dashboard view.
  app.innerHTML = renderDashboard();

  // Ask user overlay.
  if (askData) {
    const overlay = document.createElement('div');
    overlay.innerHTML = renderAskUser();
    app.appendChild(overlay.firstElementChild);
    attachAskListeners();
  }

  // Auto-scroll feed.
  const feed = document.querySelector('.feed-scroll');
  if (feed) {
    feed.scrollTop = feed.scrollHeight;
  }
}

// --- Views ---

function renderConnecting() {
  return `
    <div class="input-view">
      <div class="banner">WAR ROOM v6</div>
      <div class="tagline">Multi-LLM Debate Arena</div>
      <div class="input-label">Connecting to server...</div>
    </div>
  `;
}

function renderStartScreen() {
  return `
    <div class="input-view">
      <div class="banner">WAR ROOM v6</div>
      <div class="tagline">Multi-LLM Debate Arena</div>

      <div class="model-lineup">
        ${Object.entries(MODEL_COLORS).map(([key, color]) =>
          `<span class="model-lineup-chip" style="color:${color}">${key}</span>`
        ).join('')}
      </div>

      <div class="round-pipeline">
        ${ROUND_NAMES.join(' \u203a ')}
      </div>

      <div class="preset-selector">
        ${PRESETS.map(p =>
          `<button class="preset-btn ${selectedPreset === p.id ? 'active' : ''}" data-preset="${p.id}">${p.name}</button>`
        ).join('')}
      </div>

      <div class="options-row">
        <label class="option-check">
          <input type="checkbox" id="cheap-mode" ${cheapMode ? 'checked' : ''}>
          Cheap mode
        </label>
        <label class="option-check">
          <input type="checkbox" id="no-discovery" ${noDiscovery ? 'checked' : ''}>
          Skip discovery
        </label>
      </div>

      <button class="start-btn" id="start-btn">Start Debate</button>
    </div>
  `;
}

function renderAPIKeyScreen() {
  return `
    <div class="input-view">
      <div class="banner">WAR ROOM v6</div>
      <div class="tagline">Multi-LLM Debate Arena</div>
      <div class="input-label">OpenRouter API key not found. Enter your key below:</div>
      <input type="password" class="input-field" id="api-key-input" placeholder="sk-or-..." autofocus>
      <div class="input-hint">Stored in macOS Keychain. Press Enter to save.</div>
    </div>
  `;
}

function renderTopicScreen() {
  return `
    <div class="input-view">
      <div class="banner">WAR ROOM v6</div>
      <div class="tagline">Multi-LLM Debate Arena</div>

      <div class="model-lineup">
        ${Object.entries(MODEL_COLORS).map(([key, color]) =>
          `<span class="model-lineup-chip" style="color:${color}">${key}</span>`
        ).join('')}
      </div>

      <div class="input-label">Enter your mission or topic for the debate:</div>
      <input type="text" class="input-field" id="topic-input" placeholder="e.g. Should we adopt microservices or a monolith?" autofocus>
      <div class="input-hint">Press Enter to start</div>
    </div>
  `;
}

function renderErrorView() {
  return `
    <div class="error-view">
      <div class="error-icon">\u2717</div>
      <div class="error-message">${escapeHtml(state.error || 'Unknown error')}</div>
      <div class="input-hint" style="margin-top: 16px">Close the window to exit.</div>
    </div>
  `;
}

function renderDashboard() {
  if (!state) return '<div class="input-view"><div class="input-label">Loading...</div></div>';

  const roundName = state.rounds && state.currentRound >= 0 && state.currentRound < state.rounds.length
    ? state.rounds[state.currentRound].name
    : '';

  const roundLabel = roundName
    ? (state.phase === 'discovery' || state.phase === 'ask_user'
      ? 'Discovery'
      : `Round ${state.currentRound + 1}/6 ${roundName}`)
    : '';

  return `
    <div class="header">
      <div class="header-left">
        <span class="header-title">WAR ROOM v6</span>
        ${state.cheapMode ? '<span class="cheap-badge">CHEAP</span>' : ''}
      </div>
      <div class="header-center">${escapeHtml(roundLabel)}</div>
      <div class="header-right">
        <span class="cost-display">$${(state.totalCost || 0).toFixed(4)}</span>
        <span class="elapsed-display">${formatDuration(state.elapsed || 0)}</span>
        <span class="connection-status">
          <span class="connection-dot ${connected ? '' : 'disconnected'}"></span>
        </span>
      </div>
    </div>
    <div class="body">
      <div class="column roster-col">
        <div class="column-title">MODELS</div>
        <div class="column-content">
          ${renderRoster()}
        </div>
      </div>
      <div class="col-sep"></div>
      <div class="column feed-col">
        <div class="column-title">ACTIVITY</div>
        <div class="column-content feed-scroll">
          ${renderFeed()}
        </div>
      </div>
      <div class="col-sep"></div>
      <div class="column stats-col">
        <div class="column-title">STATS</div>
        <div class="column-content">
          ${renderStats()}
        </div>
      </div>
    </div>
    <div class="status-bar">
      <span>${escapeHtml(state.statusLine || '')}</span>
      <span>${state.phase === 'complete' ? 'Debate complete.' : ''}</span>
    </div>
  `;
}

function renderRoster() {
  if (!state || !state.models) return '';
  return state.models.map(m => {
    const color = MODEL_COLORS[m.key] || '#ccc';
    const indicator = statusIndicator(m.status);
    return `
      <div class="model-entry">
        <div class="model-name-row">
          <span class="model-indicator">${indicator}</span>
          <span class="model-name" style="color:${color}">${m.key}</span>
        </div>
        <div class="model-detail">
          ${m.codename ? `<span class="model-codename">${escapeHtml(m.codename)}</span>` : ''}
          ${m.cost > 0 ? `<span class="model-cost">$${m.cost.toFixed(3)}</span>` : ''}
        </div>
      </div>
    `;
  }).join('');
}

function renderFeed() {
  if (!state || !state.activities || state.activities.length === 0) {
    // Fallback to log lines.
    if (state && state.logLines && state.logLines.length > 0) {
      return state.logLines.map(l => `<div style="color:var(--fg-dim)">${escapeHtml(l)}</div>`).join('');
    }
    return '<div style="color:var(--fg-dim)">Waiting for activity...</div>';
  }

  let html = '';
  let currentRound = -999;

  for (const entry of state.activities) {
    if (entry.isSystem) {
      html += `<div class="system-entry">${escapeHtml(entry.label)}</div>`;
      if (entry.excerpt) {
        html += `<div class="activity-excerpt">${escapeHtml(entry.excerpt)}</div>`;
      }
      continue;
    }

    if (entry.round !== currentRound) {
      currentRound = entry.round;
      const rName = entry.round < 0 ? 'DISCOVERY' : `R${entry.round} ${entry.roundName}`;
      html += `<div class="round-header">${escapeHtml(rName)}</div><hr class="round-rule">`;
    }

    const color = MODEL_COLORS[entry.modelKey] || '#ccc';
    const codePart = entry.codename && entry.round >= 0
      ? ` <span style="color:var(--fg-dim)">(${escapeHtml(entry.codename)})</span>`
      : '';

    if (entry.status === 'done') {
      html += `
        <div class="activity-entry">
          <div class="activity-model-line">
            <span style="color:${color};font-weight:600">${entry.modelKey}</span>${codePart}
            <span class="activity-chars">${formatNumber(entry.charCount)} ch</span>
          </div>
          ${entry.excerpt ? `<div class="activity-excerpt">${escapeHtml(entry.excerpt)}</div>` : ''}
        </div>
      `;
    } else if (entry.status === 'calling') {
      html += `
        <div class="activity-entry">
          <div class="activity-model-line">
            <span style="color:${color};font-weight:600">${entry.modelKey}</span>${codePart}
            <span class="activity-spinner">\u25cf</span>
            <span class="activity-calling">calling...</span>
          </div>
          ${entry.excerpt ? `<div class="activity-excerpt">${escapeHtml(entry.excerpt)}</div>` : ''}
        </div>
      `;
    } else if (entry.status === 'error') {
      html += `
        <div class="activity-entry">
          <div class="activity-model-line">
            <span style="color:${color};font-weight:600">${entry.modelKey}</span>${codePart}
            <span class="activity-error">\u2717 error</span>
          </div>
          ${entry.excerpt ? `<div class="activity-excerpt" style="color:var(--error)">${escapeHtml(entry.excerpt)}</div>` : ''}
        </div>
      `;
    }
  }

  return html;
}

function renderStats() {
  if (!state) return '';
  return `
    <div class="stats-section">
      <div class="stats-label">Tokens</div>
      <div class="stats-row"><span class="stats-key">In:</span> ${formatNumber(state.promptTokens || 0)}</div>
      <div class="stats-row"><span class="stats-key">Out:</span> ${formatNumber(state.completionTokens || 0)}</div>
    </div>
    <div class="stats-section">
      <div class="stats-label">Cost</div>
      <div class="stats-row"><span class="stats-key">Total:</span> <span style="color:var(--cost)">$${(state.totalCost || 0).toFixed(4)}</span></div>
    </div>
    <div class="stats-section">
      <div class="stats-label">Rounds</div>
      ${(state.rounds || []).map(r => {
        const indicator = roundIndicator(r.status);
        const cls = r.status === 'active' ? 'round-active' : r.status === 'done' ? 'round-done' : 'round-pending';
        return `<div class="round-status-entry ${cls}">${indicator} ${r.index} ${escapeHtml(r.name)}</div>`;
      }).join('')}
    </div>
  `;
}

function renderAskUser() {
  if (!askData || !askData.questions) return '';

  const questions = askData.questions;
  let html = `<div class="ask-overlay">
    <div class="ask-modal">
      <div style="color:var(--fg-dim);margin-bottom:12px;font-size:12px">Discovery \u2014 Opus is asking:</div>`;

  questions.forEach((q, qi) => {
    html += `
      <div class="ask-question">${escapeHtml(q.question)}</div>
    `;

    (q.options || []).forEach((opt, oi) => {
      const sel = askSelections[qi] && askSelections[qi].selected.has(oi);
      html += `
        <div class="ask-option ${sel ? 'selected' : ''}" data-qi="${qi}" data-oi="${oi}">
          <div class="ask-option-label">${oi + 1}. ${escapeHtml(opt.label)}</div>
          <div class="ask-option-desc">${escapeHtml(opt.description)}</div>
        </div>
      `;
    });

    html += `
      <div class="ask-other">
        <input type="text" placeholder="Other: type your answer..." data-qi="${qi}" class="ask-custom-input"
          value="${escapeHtml((askSelections[qi] && askSelections[qi].custom) || '')}">
      </div>
    `;
  });

  html += `
    <div class="ask-actions">
      <button class="ask-btn cancel" id="ask-cancel">Cancel</button>
      <button class="ask-btn" id="ask-submit">Submit</button>
    </div>
    </div></div>`;

  return html;
}

// --- Event listeners ---

function attachStartListeners() {
  document.querySelectorAll('.preset-btn').forEach(btn => {
    btn.addEventListener('click', () => {
      selectedPreset = btn.dataset.preset;
      render();
    });
  });

  const cheapCheck = document.getElementById('cheap-mode');
  if (cheapCheck) {
    cheapCheck.addEventListener('change', () => { cheapMode = cheapCheck.checked; });
  }

  const noDiscCheck = document.getElementById('no-discovery');
  if (noDiscCheck) {
    noDiscCheck.addEventListener('change', () => { noDiscovery = noDiscCheck.checked; });
  }

  const startBtn = document.getElementById('start-btn');
  if (startBtn) {
    startBtn.addEventListener('click', () => {
      started = true;
      send({
        type: 'start',
        data: {
          preset: selectedPreset,
          cheapMode,
          noDiscovery,
        },
      });
      render();
    });
  }
}

function attachAPIKeyListeners() {
  const input = document.getElementById('api-key-input');
  if (input) {
    input.focus();
    input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        const key = input.value.trim();
        if (key) {
          send({ type: 'set_api_key', data: { key } });
        }
      }
    });
  }
}

function attachTopicListeners() {
  const input = document.getElementById('topic-input');
  if (input) {
    input.focus();
    input.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        const topic = input.value.trim();
        if (topic) {
          needsTopic = false;
          send({ type: 'set_topic', data: { topic } });
          render();
        }
      }
    });
  }
}

function attachAskListeners() {
  document.querySelectorAll('.ask-option').forEach(el => {
    el.addEventListener('click', () => {
      const qi = parseInt(el.dataset.qi);
      const oi = parseInt(el.dataset.oi);
      if (!askSelections[qi]) askSelections[qi] = { selected: new Set(), custom: '' };

      const q = askData.questions[qi];
      if (q.multiSelect) {
        if (askSelections[qi].selected.has(oi)) {
          askSelections[qi].selected.delete(oi);
        } else {
          askSelections[qi].selected.add(oi);
        }
      } else {
        askSelections[qi].selected = new Set([oi]);
      }
      render();
    });
  });

  document.querySelectorAll('.ask-custom-input').forEach(el => {
    el.addEventListener('input', () => {
      const qi = parseInt(el.dataset.qi);
      if (!askSelections[qi]) askSelections[qi] = { selected: new Set(), custom: '' };
      askSelections[qi].custom = el.value;
    });
  });

  const cancelBtn = document.getElementById('ask-cancel');
  if (cancelBtn) {
    cancelBtn.addEventListener('click', () => {
      send({ type: 'ask_answer', data: { cancelled: true, answers: [] } });
      askData = null;
      render();
    });
  }

  const submitBtn = document.getElementById('ask-submit');
  if (submitBtn) {
    submitBtn.addEventListener('click', () => {
      const answers = askData.questions.map((_, qi) => {
        const sel = askSelections[qi] || { selected: new Set(), custom: '' };
        return {
          selected: Array.from(sel.selected),
          custom: sel.custom || undefined,
        };
      });
      send({ type: 'ask_answer', data: { cancelled: false, answers } });
      askData = null;
      render();
    });
  }
}

// --- Helpers ---

function statusIndicator(status) {
  switch (status) {
    case 'done': return '<span style="color:var(--success)">\u2713</span>';
    case 'calling': return '<span style="color:var(--accent)">\u25cf</span>';
    case 'error': return '<span style="color:var(--error)">\u2717</span>';
    case 'skip': return '<span style="color:var(--fg-dim)">\u2014</span>';
    default: return '<span style="color:var(--fg-dim)">\u00b7</span>';
  }
}

function roundIndicator(status) {
  switch (status) {
    case 'done': return '\u2713';
    case 'active': return '\u25b6';
    default: return '\u00b7';
  }
}

function formatDuration(seconds) {
  const m = Math.floor(seconds / 60);
  const s = Math.floor(seconds % 60);
  if (m > 0) return `${m}m ${s.toString().padStart(2, '0')}s`;
  return `${s}s`;
}

function formatNumber(n) {
  if (n === 0) return '0';
  return n.toLocaleString('en-US');
}

function escapeHtml(str) {
  if (!str) return '';
  return str.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

function renderError(msg) {
  app.innerHTML = `
    <div class="error-view">
      <div class="error-icon">\u2717</div>
      <div class="error-message">${escapeHtml(msg)}</div>
    </div>
  `;
}

// --- Periodic state refresh ---
setInterval(() => {
  if (connected && started && state && !state.phase?.match(/^(complete|error|init)$/)) {
    send({ type: 'get_state' });
  }
}, 2000);

// --- Init ---
connect();
