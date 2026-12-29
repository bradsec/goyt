/**
 * goyt UI integration tests.
 * Requires a running server: GOYT_PORT=3000 ./goyt (or set TEST_BASE_URL).
 */

import puppeteer from 'puppeteer';

const BASE_URL = process.env.TEST_BASE_URL || 'http://localhost:3000';

interface TestResult { name: string; passed: boolean; detail: string }
const results: TestResult[] = [];

function record(name: string, passed: boolean, detail = '') {
  results.push({ name, passed, detail });
  const mark = passed ? 'PASS' : 'FAIL';
  console.log(`${mark}  ${name}${detail ? ` (${detail})` : ''}`);
}

async function run() {
  const browser = await puppeteer.launch({
    headless: true,
    args: ['--no-sandbox', '--disable-setuid-sandbox'],
  });

  const page = await browser.newPage();
  const consoleErrors: string[] = [];
  page.on('console', (msg) => {
    if (msg.type() === 'error') consoleErrors.push(msg.text());
  });
  page.on('pageerror', (err) => consoleErrors.push(err instanceof Error ? err.message : String(err)));

  try {
    // Page loads
    const response = await page.goto(BASE_URL, { waitUntil: 'networkidle0', timeout: 20000 });
    const status = response?.status();
    record('page loads with HTTP 200', status === 200, `status ${status ?? 'no response'}`);

    const title = await page.title();
    record('page title set', title.includes('goyt'), title);

    // Core form contract
    for (const id of ['url-input', 'type-select', 'quality-select', 'format-select', 'submit-button', 'download-form']) {
      const present = await page.$(`#${id}`) !== null;
      record(`#${id} present`, present);
    }

    // Submit disabled until a URL validates
    const initiallyDisabled = await page.$eval('#submit-button', (el) => (el as HTMLButtonElement).disabled);
    record('submit disabled before input', initiallyDisabled);

    // Invalid URL keeps submit disabled
    await page.type('#url-input', 'not-a-url');
    await new Promise((r) => setTimeout(r, 1500));
    const stillDisabled = await page.$eval('#submit-button', (el) => (el as HTMLButtonElement).disabled);
    record('submit stays disabled for invalid input', stillDisabled);

    // Ledger sections exist
    for (const id of ['downloading-section', 'processing-section', 'queued-section', 'completed-section', 'failed-section', 'empty-board']) {
      const present = await page.$(`#${id}`) !== null;
      record(`#${id} present`, present);
    }

    // The form and the default-format setting must offer the same audio formats
    await page.select('#type-select', 'audio');
    const optionValues = (selector: string) => page.$$eval(`${selector} option`, (els) => els.map((el) => (el as HTMLOptionElement).value).join());
    const audioFormats = await optionValues('#format-select');
    record('audio formats offered', audioFormats === 'mp3,m4a,aac,ogg,wav,flac', audioFormats);
    record('default audio formats match the form', await optionValues('#default_audio_format') === audioFormats);
    await page.select('#type-select', 'video');
    record('video formats restored', await optionValues('#format-select') === 'mp4,mkv,webm,avi');

    // Settings panel opens and exposes expected fields
    await page.click('#settings-toggle');
    await page.waitForSelector('#settings-panel.show', { timeout: 5000 });
    // Let the slide-in transition finish before interacting with the panel.
    await new Promise((r) => setTimeout(r, 400));
    record('settings panel opens', true);

    for (const name of ['download_path', 'max_concurrent_downloads', 'cookies_file_path', 'enable_hardware_acceleration']) {
      const present = await page.$(`#settings-form [name="${name}"]`) !== null;
      record(`settings field ${name} present`, present);
    }

    // Executable paths are no longer web-editable (security: API-5); the inputs
    // must not be present in the settings form.
    for (const name of ['yt_dlp_path', 'ffmpeg_path']) {
      const absent = await page.$(`#settings-form [name="${name}"]`) === null;
      record(`settings field ${name} removed`, absent);
    }

    await page.click('#settings-close');
    await new Promise((r) => setTimeout(r, 400));

    // Banner present and theme toggle removed
    const banner = await page.evaluate(async () => {
      await document.fonts.ready;
      return {
        shown: (document.querySelector<HTMLImageElement>('.banner img')?.naturalWidth ?? 0) > 0,
        loaded: Array.from(document.fonts).some(
          (face) => face.family === 'TermBlock' && face.status === 'loaded',
        ),
      };
    });
    record('wordmark shown', banner.shown);
    record('TermBlock font loaded', banner.loaded);
    const themeToggleGone = await page.$('#theme-toggle') === null;
    record('theme toggle removed', themeToggleGone);

    // API reachable from page context
    const health = await page.evaluate(async () => {
      const res = await fetch('/api/health');
      return res.ok;
    });
    record('/api/health reachable', health);

    // Media player dialog present and closed on load
    const dialogState = await page.evaluate(() => {
      const d = document.getElementById('media-player-modal');
      return { exists: !!d, open: d instanceof HTMLDialogElement ? d.open : true };
    });
    if (!dialogState.exists) throw new Error('media-player-modal dialog missing');
    if (dialogState.open) throw new Error('media-player-modal should be closed on load');
    record('media player dialog present and closed', true);

    // A refresh that answers late must not replace a newer list. Runs on its
    // own instance with a stub API, passed as a string so the bundler leaves
    // the browser-side import alone.
    const newestWins = await page.evaluate(`(async () => {
      const { DownloadManager } = await import('/assets/js/modules/download-manager.js');
      const pending = [];
      const status = [];
      const manager = new DownloadManager(
        { getDownloads: () => new Promise((resolve, reject) => pending.push({ resolve, reject })) },
        { updateConnectionStatus: (ok) => status.push(ok), showNotification: () => {} },
      );
      manager.renderDownloads = () => {};
      const item = (id) => ({ id, status: 'completed', url: id, type: 'video', quality: 'best', format: 'mp4', created_at: '2026-01-01T00:00:00Z' });
      const refreshes = [manager.refreshDownloads(), manager.refreshDownloads(), manager.refreshDownloads()];
      pending[2].resolve([item('new')]);
      await refreshes[2];
      pending[0].resolve([item('old'), item('new')]);
      pending[1].reject(new Error('late failure'));
      await Promise.all(refreshes);
      return manager.downloads.map((d) => d.id).join() === 'new' && status.join() === 'true';
    })()`);
    record('late refresh does not replace newer downloads', newestWins === true);

    // Mobile layout does not overflow horizontally
    await page.setViewport({ width: 390, height: 760 });
    await new Promise((r) => setTimeout(r, 400));
    const overflow = await page.evaluate(() => document.documentElement.scrollWidth > document.documentElement.clientWidth + 1);
    record('no horizontal overflow at 390px', !overflow);

    // Console must be clean (polling noise excluded if server restarts mid-run)
    const realErrors = consoleErrors.filter((e) => !e.includes('ERR_CONNECTION_REFUSED'));
    record('no console errors', realErrors.length === 0, realErrors.slice(0, 3).join(' | '));
  } catch (err) {
    record('test run completed', false, err instanceof Error ? err.message : String(err));
  } finally {
    await browser.close();
  }

  const failed = results.filter((r) => !r.passed);
  console.log(`\n${results.length - failed.length}/${results.length} passed`);
  process.exit(failed.length === 0 ? 0 : 1);
}

run();
