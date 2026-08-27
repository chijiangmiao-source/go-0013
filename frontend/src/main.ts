import "./style.css";

type Health = {
  status: string;
  accepted_pings: number;
};

type RevisionState = {
  id: string;
  line_id: string;
  status: string;
  version: number;
  frozen_input_hash?: string;
  selected_profile_id?: string;
  approved_result_hash?: string;
};

const app = document.querySelector<HTMLDivElement>("#app")!;
let activeRevision = "line-demo-r1";

async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(path, {
    ...init,
    headers: { "content-type": "application/json", ...(init?.headers ?? {}) },
  });
  const text = await response.text();
  const data = text ? JSON.parse(text) : {};
  if (!response.ok) {
    throw new Error(`${data.code ?? response.status}: ${data.message ?? text}`);
  }
  return data as T;
}

async function loadHealth(): Promise<void> {
  const health = await api<Health>("/api/v1/health");
  app.innerHTML = `
    <section class="shell">
      <header>
        <p>Nearshore multibeam service</p>
        <h1>Correction and archive console</h1>
      </header>
      <main class="workspace">
        <section class="panel">
          <h2>Live State</h2>
          <dl>
            <div><dt>Backend</dt><dd>${health.status}</dd></div>
            <div><dt>Accepted pings</dt><dd>${health.accepted_pings}</dd></div>
            <div><dt>Revision</dt><dd id="revision-state">Not loaded</dd></div>
          </dl>
          <div class="actions">
            <button id="refresh" type="button">Refresh</button>
            <button id="query" type="button">Query revision</button>
            <button id="events" type="button">Events</button>
            <button id="manifest" type="button">Manifest</button>
          </div>
        </section>
        <section class="panel">
          <h2>Register</h2>
          <div class="grid">
            <label>Leg JSON<textarea id="leg-json">${JSON.stringify(defaultLeg(), null, 2)}</textarea></label>
            <label>Line JSON<textarea id="line-json">${JSON.stringify(defaultLine(), null, 2)}</textarea></label>
            <label>Profile JSON<textarea id="profile-json">${JSON.stringify(defaultProfile(), null, 2)}</textarea></label>
          </div>
          <div class="actions">
            <button id="create-leg" type="button">Create leg</button>
            <button id="create-line" type="button">Create line</button>
            <button id="create-profile" type="button">Create profile</button>
          </div>
        </section>
        <section class="panel">
          <h2>Correction Flow</h2>
          <label>Ping Batch JSON<textarea id="pings-json">${JSON.stringify(defaultBatch(), null, 2)}</textarea></label>
          <div class="actions">
            <button id="upload-pings" type="button">Upload pings</button>
            <button id="submit" type="button">Submit</button>
            <button id="start" type="button">Start</button>
            <button id="review" type="button">Review</button>
            <button id="seal" type="button">Seal</button>
          </div>
        </section>
        <section class="panel output">
          <h2>Response</h2>
          <pre id="output">Ready</pre>
        </section>
      </main>
    </section>
  `;
  bind();
}

loadHealth().catch((error: unknown) => {
  app.textContent = error instanceof Error ? error.message : "Unable to load backend state";
});

function bind(): void {
  const output = document.querySelector<HTMLPreElement>("#output")!;
  const show = (value: unknown) => {
    output.textContent = JSON.stringify(value, null, 2);
  };
  document.querySelector<HTMLButtonElement>("#refresh")!.addEventListener("click", loadHealth);
  document.querySelector<HTMLButtonElement>("#create-leg")!.addEventListener("click", async () => {
    show(await api("/api/v1/legs", post(read("leg-json"))));
  });
  document.querySelector<HTMLButtonElement>("#create-line")!.addEventListener("click", async () => {
    const line = read("line-json") as { id: string; leg_id: string };
    const response = await api<{ revision_id: string }>(`/api/v1/legs/${line.leg_id}/lines`, post(line));
    activeRevision = response.revision_id;
    show(response);
  });
  document.querySelector<HTMLButtonElement>("#create-profile")!.addEventListener("click", async () => {
    show(await api("/api/v1/profiles", post(read("profile-json"))));
  });
  document.querySelector<HTMLButtonElement>("#upload-pings")!.addEventListener("click", async () => {
    show(await api("/api/v1/lines/line-demo/pings:batch", post(read("pings-json"))));
  });
  document.querySelector<HTMLButtonElement>("#submit")!.addEventListener("click", async () => {
    const rev = await revision();
    show(await api(`/api/v1/revisions/${activeRevision}:submit`, post({ expected_version: rev.version, operation_id: "submit-ui" })));
  });
  document.querySelector<HTMLButtonElement>("#start")!.addEventListener("click", async () => {
    const rev = await revision();
    show(await api(`/api/v1/revisions/${activeRevision}:start-correction`, post({ expected_version: rev.version, operation_id: "start-ui" })));
  });
  document.querySelector<HTMLButtonElement>("#review")!.addEventListener("click", async () => {
    const rev = await revision();
    show(await api(`/api/v1/revisions/${activeRevision}:review`, post({ expected_version: rev.version, operation_id: "review-ui", reviewer: "frontend", decision: "approve", reason: "fixture checked" })));
  });
  document.querySelector<HTMLButtonElement>("#seal")!.addEventListener("click", async () => {
    const rev = await revision();
    show(await api(`/api/v1/revisions/${activeRevision}:seal`, post({ expected_version: rev.version, operation_id: "seal-ui" })));
  });
  document.querySelector<HTMLButtonElement>("#query")!.addEventListener("click", async () => show(await revision()));
  document.querySelector<HTMLButtonElement>("#events")!.addEventListener("click", async () => show(await api(`/api/v1/revisions/${activeRevision}/events`)));
  document.querySelector<HTMLButtonElement>("#manifest")!.addEventListener("click", async () => show(await api(`/api/v1/revisions/${activeRevision}/manifest`)));
}

async function revision(): Promise<RevisionState> {
  const data = await api<RevisionState>(`/api/v1/revisions/${activeRevision}`);
  document.querySelector<HTMLDListElement>("#revision-state")!.textContent = `${data.status} v${data.version}`;
  return data;
}

function read(id: string): unknown {
  return JSON.parse(document.querySelector<HTMLTextAreaElement>(`#${id}`)!.value);
}

function post(value: unknown): RequestInit {
  return { method: "POST", body: JSON.stringify(value) };
}

function defaultLeg(): unknown {
  return { id: "leg-demo", name: "Nearshore demo leg", epsg: 4326, starts_at: "2026-08-27T00:00:00Z", ends_at: "2026-08-27T02:00:00Z", version: 1 };
}

function defaultLine(): unknown {
  return { id: "line-demo", leg_id: "leg-demo", start: { latitude_deg: 31, longitude_deg: 121.9 }, end: { latitude_deg: 31.02, longitude_deg: 122.1 }, crosses_antimeridian: false, sonar_config_id: "default", sonar_config_version: 1 };
}

function defaultProfile(): unknown {
  return {
    profile_id: "profile-demo",
    version: 1,
    position: { latitude_deg: 31.01, longitude_deg: 122 },
    collected_at: "2026-08-27T00:30:00Z",
    valid_from: "2026-08-27T00:00:00Z",
    valid_until: "2026-08-27T02:00:00Z",
    quality: "A",
    coverage_depth_m: 120,
    samples: [
      { depth_m: 0, sound_speed_mps: 1500 },
      { depth_m: 60, sound_speed_mps: 1498 },
      { depth_m: 120, sound_speed_mps: 1502 },
    ],
  };
}

function defaultBatch(): unknown {
  return {
    pings: [1, 2, 3].map((sequence) => ({
      leg_id: "leg-demo",
      line_id: "line-demo",
      ping_sequence: sequence,
      observed_at: `2026-08-27T00:0${sequence}:00Z`,
      navigation: { latitude_deg: 31 + sequence / 1000, longitude_deg: 122 },
      beams: [
        { beam_index: 1, two_way_travel_time: 0.12, travel_time_unit: "s", beam_angle: -10, beam_angle_unit: "deg", estimated_depth: 90, estimated_depth_unit: "m" },
        { beam_index: 2, two_way_travel_time: 0.12, travel_time_unit: "s", beam_angle: 0, beam_angle_unit: "deg", estimated_depth: 90, estimated_depth_unit: "m" },
        { beam_index: 3, two_way_travel_time: 0.12, travel_time_unit: "s", beam_angle: 10, beam_angle_unit: "deg", estimated_depth: 90, estimated_depth_unit: "m" },
      ],
    })),
  };
}
