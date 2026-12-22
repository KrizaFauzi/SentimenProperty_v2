// Polling daftar untuk kartu Model Hugging Face: muat, lalu muat ulang tiap `interval` selama
// `shouldPoll()` true. Jawaban muat yang berjalan sebelum perubahan lokal (`changed()`) atau `stop()`
// dibuang, supaya daftar terbaru tidak tertimpa data lama.

type Options<T> = {
	fetch: () => Promise<T>;
	apply: (value: T) => void;
	/** Dipanggil saat muat gagal (polling tetap lanjut bila `shouldPoll()`). */
	fail: (error: unknown) => void;
	shouldPoll: () => boolean;
	interval: number;
};

export type Poller = {
	load: () => Promise<void>;
	/** Daftar diubah di browser (tambah/ulang/hapus): buang muat yang berjalan, jadwalkan ulang. */
	changed: () => void;
	stop: () => void;
};

export function createPoller<T>(o: Options<T>): Poller {
	let seq = 0;
	let stopped = false;
	let timer: ReturnType<typeof setTimeout> | undefined;

	function schedule() {
		clearTimeout(timer);
		if (!stopped && o.shouldPoll()) timer = setTimeout(load, o.interval);
	}

	async function load() {
		const mine = ++seq;
		try {
			const value = await o.fetch();
			if (mine !== seq || stopped) return;
			o.apply(value);
		} catch (e) {
			if (mine !== seq || stopped) return;
			o.fail(e);
		}
		schedule();
	}

	return {
		load,
		changed() {
			seq++;
			schedule();
		},
		stop() {
			stopped = true;
			seq++;
			clearTimeout(timer);
		}
	};
}
