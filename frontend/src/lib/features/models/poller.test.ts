import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createPoller } from './poller';

/** Janji yang bisa diselesaikan dari luar (mensimulasikan request yang masih berjalan). */
function deferred<T>() {
	let resolve!: (v: T) => void;
	let reject!: (e: unknown) => void;
	const promise = new Promise<T>((res, rej) => ((resolve = res), (reject = rej)));
	return { promise, resolve, reject };
}

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe('createPoller', () => {
	it('memuat ulang tiap interval selama shouldPoll true, berhenti bila false', async () => {
		let polling = true;
		const fetch = vi.fn(async () => 'x');
		const apply = vi.fn();
		const p = createPoller({ fetch, apply, fail: vi.fn(), shouldPoll: () => polling, interval: 1000 });
		await p.load();
		expect(apply).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1000);
		expect(fetch).toHaveBeenCalledTimes(2);
		polling = false;
		await vi.advanceTimersByTimeAsync(5000);
		expect(fetch).toHaveBeenCalledTimes(3);
	});

	it('jawaban muat yang berjalan sebelum changed() dibuang', async () => {
		const d = deferred<string>();
		const apply = vi.fn();
		const p = createPoller({ fetch: () => d.promise, apply, fail: vi.fn(), shouldPoll: () => false, interval: 1000 });
		const pending = p.load();
		p.changed();
		d.resolve('lama');
		await pending;
		expect(apply).not.toHaveBeenCalled();
	});

	it('changed() selama muat berjalan tetap menjadwalkan polling berikutnya', async () => {
		let calls = 0;
		const first = deferred<string>();
		const fetch = vi.fn(() => (calls++ === 0 ? first.promise : Promise.resolve('baru')));
		const apply = vi.fn();
		const p = createPoller({ fetch, apply, fail: vi.fn(), shouldPoll: () => true, interval: 1000 });
		const pending = p.load();
		p.changed();
		first.resolve('lama');
		await pending;
		await vi.advanceTimersByTimeAsync(1000);
		expect(fetch).toHaveBeenCalledTimes(2);
		expect(apply).toHaveBeenCalledWith('baru');
	});

	it('galat memanggil fail lalu tetap menjadwalkan bila masih polling', async () => {
		const fetch = vi.fn(async () => {
			throw new Error('jaringan');
		});
		const fail = vi.fn();
		const p = createPoller({ fetch, apply: vi.fn(), fail, shouldPoll: () => true, interval: 1000 });
		await p.load();
		expect(fail).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1000);
		expect(fetch).toHaveBeenCalledTimes(2);
	});

	it('stop() menghentikan jadwal dan membuang jawaban yang datang kemudian', async () => {
		const d = deferred<string>();
		const fetch = vi.fn(() => d.promise);
		const apply = vi.fn();
		const p = createPoller({ fetch, apply, fail: vi.fn(), shouldPoll: () => true, interval: 1000 });
		const pending = p.load();
		p.stop();
		d.resolve('x');
		await pending;
		await vi.advanceTimersByTimeAsync(5000);
		expect(apply).not.toHaveBeenCalled();
		expect(fetch).toHaveBeenCalledTimes(1);
	});
});
