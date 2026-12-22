import { describe, expect, it } from 'vitest';
import { classify, formatScore, score, total, type Counts, type Sentiment } from '#lib/sentiment.js';
import {
	attentionList,
	complaintInsight,
	emptyPeriodText,
	filterTexts,
	formatShortDate,
	keepFilters,
	kindCounts,
	needsAttention,
	overallCounts,
	pageRegions,
	aspectSearch,
	emptyFilterText,
	parsePeriod,
	rangeLabel,
	REGION_PAGE_SIZE,
	periodSearch,
	periodSpanLabel,
	rankRegions,
	reportCsv,
	shapesBounds,
	sumCounts,
	SUMMARY_PERIODS,
	textRegion,
	textsSubtitle,
	trendInsight,
	trendTitle,
	withData
} from './dashboard';
import { aspects, cloudWords, regions, shapeFor, texts, trend } from './sample-data';

describe('data contoh konsisten', () => {
	it('total daerah = total aspek = total tren = 1.240', () => {
		const all = sumCounts(regions);
		expect(all).toEqual({ pos: 451, neu: 397, neg: 392 });
		expect(sumCounts(aspects)).toEqual(all);
		expect(sumCounts(trend)).toEqual(all);
		expect(total(all)).toBe(1240);
	});

	it('skor keseluruhan 0,05 dan skor daerah sesuai mockup', () => {
		expect(formatScore(score(sumCounts(regions)))).toBe('0,05');
		const byId = Object.fromEntries(rankRegions(regions).map((r) => [r.id, formatScore(r.score)]));
		expect(byId['surabaya-utara']).toBe('−0,30');
		expect(byId['gresik']).toBe('0,09');
		expect(byId['bangkalan']).toBe('0,36');
	});

	it('setiap daerah punya batas wilayah', () => {
		for (const r of regions) expect(shapeFor(r.id).length).toBeGreaterThan(0);
	});

	it('16 teks contoh: 6 positif, 5 negatif, 5 netral; kata word cloud muncul di teks', () => {
		expect(kindCounts(texts, {})).toEqual({ all: 16, pos: 6, neg: 5, neu: 5 });
		for (const w of cloudWords) expect(texts.some((t) => t.words.includes(w.lemma))).toBe(true);
		const ids = new Set(regions.map((r) => r.id));
		for (const t of texts) expect(ids.has(t.regionId)).toBe(true);
	});
});

describe('rankRegions', () => {
	it('skor terendah di atas, data kurang paling bawah', () => {
		const ranked = rankRegions(regions);
		expect(ranked[0].id).toBe('surabaya-utara');
		expect(ranked.at(-1)?.id).toBe('lamongan');
		expect(ranked.at(-1)?.kind).toBe('nodata');
		expect(ranked.at(-2)?.id).toBe('bangkalan');
	});

	it('needsAttention hanya mengembalikan daerah negatif', () => {
		expect(needsAttention(regions)?.id).toBe('surabaya-utara');
		expect(needsAttention([{ counts: { pos: 30, neu: 10, neg: 0 } }])).toBeUndefined();
	});
});

describe('classify sama dengan Go', () => {
	// Tabel yang sama dengan classifyCases di backend/internal/summary/rank_test.go (peringkat dihitung
	// di Go, warna peta di sini). Ubah keduanya sekaligus.
	const cases: [Counts, Sentiment][] = [
		[{ pos: 0, neu: 0, neg: 0 }, 'nodata'],
		[{ pos: 14, neu: 0, neg: 0 }, 'nodata'],
		[{ pos: 15, neu: 0, neg: 0 }, 'pos'],
		[{ pos: 2, neu: 18, neg: 0 }, 'neu'],
		[{ pos: 0, neu: 18, neg: 2 }, 'neu'],
		[{ pos: 3, neu: 17, neg: 0 }, 'pos'],
		[{ pos: 0, neu: 17, neg: 3 }, 'neg'],
		[{ pos: 3, neu: 16, neg: 1 }, 'neu']
	];
	it.each(cases)('%o → %s', (c, want) => {
		expect(classify(c)).toBe(want);
	});
});

describe('pageRegions', () => {
	// 23 daerah yang sudah urut peringkat (sama dengan TestPageRegions di Go).
	const ranked = Array.from({ length: 23 }, (_, i) => ({
		id: `r${String(i + 1).padStart(2, '0')}`,
		name: `Daerah ${i + 1}`,
		counts: { pos: 0, neu: 0, neg: 1 },
		total: 1,
		score: -1,
		kind: 'nodata' as const
	}));

	it('halaman 1: 10 baris, rank 1..10', () => {
		const p = pageRegions(ranked, 1, '30');
		expect(p).toMatchObject({ period: '30', page: 1, pageSize: REGION_PAGE_SIZE, total: 23, totalPages: 3 });
		expect(p.items.map((r) => r.rank)).toEqual([1, 2, 3, 4, 5, 6, 7, 8, 9, 10]);
		expect(p.items[0]).toEqual({ rank: 1, id: 'r01', name: 'Daerah 1', total: 1, score: -1, kind: 'nodata' });
	});
	it('halaman terakhir berisi sisa', () => {
		expect(pageRegions(ranked, 3, '90').items.map((r) => r.rank)).toEqual([21, 22, 23]);
	});
	it('halaman di luar jangkauan dijepit', () => {
		expect(pageRegions(ranked, 9, '30').page).toBe(3);
		expect(pageRegions(ranked, 0, '30').page).toBe(1);
	});
	it('fokus memindah ke halaman daerah itu; id tak dikenal diabaikan', () => {
		const p = pageRegions(ranked, 1, '30', 'r15');
		expect(p.page).toBe(2);
		expect(p.items[0].rank).toBe(11);
		expect(pageRegions(ranked, 2, '30', 'tidak-ada').page).toBe(2);
	});
	it('kosong: halaman 1 dari 0', () => {
		expect(pageRegions([], 1, '30')).toEqual({
			period: '30',
			page: 1,
			pageSize: REGION_PAGE_SIZE,
			total: 0,
			totalPages: 0,
			items: []
		});
	});
});

describe('rangeLabel', () => {
	it('rentang baris dari total daerah', () => {
		expect(rangeLabel({ page: 2, pageSize: 10, total: 23 })).toBe('11–20 dari 23 daerah');
		expect(rangeLabel({ page: 3, pageSize: 10, total: 23 })).toBe('21–23 dari 23 daerah');
		expect(rangeLabel({ page: 1, pageSize: 10, total: 0 })).toBe('0 daerah');
	});
});

describe('trendInsight', () => {
	it('menyebut naik/turun dan aspek negatif terbanyak', () => {
		expect(trendInsight(trend, aspects)).toBe(
			'Teks negatif naik dari 54 ke 80 per periode. Aspek terbesarnya: banjir.'
		);
		const down = [{ counts: { pos: 0, neu: 0, neg: 9 } }, { counts: { pos: 0, neu: 0, neg: 4 } }];
		expect(trendInsight(down, [])).toBe('Teks negatif turun dari 9 ke 4 per periode.');
	});
});

describe('filter daftar teks', () => {
	it('daerah, kata, tab, dan pencarian saling menyaring', () => {
		expect(filterTexts(texts, { regionId: 'surabaya-utara' }).map((t) => t.id)).toEqual([1, 11]);
		expect(filterTexts(texts, { word: 'harga', kind: 'neg' }).map((t) => t.id)).toEqual([15]);
		expect(filterTexts(texts, { query: '  TOL ' }).map((t) => t.id)).toEqual([2, 9, 13]);
	});

	it('jumlah tab tidak ikut tersaring oleh tab aktif', () => {
		expect(kindCounts(texts, { word: 'harga', kind: 'neg' })).toEqual({ all: 4, pos: 1, neg: 1, neu: 2 });
	});
});

describe('format & laporan', () => {
	it('tanggal pendek Indonesia', () => {
		expect(formatShortDate('2026-12-07')).toBe('7 Des');
		expect(formatShortDate('2026-11-08')).toBe('8 Nov');
	});

	it('CSV berisi daerah terurut lalu aspek, nama berkoma dikutip', () => {
		const csv = reportCsv(regions, [{ name: 'A, B', counts: { pos: 1, neu: 0, neg: 0 } }], {
			area: 'X',
			period: 'P',
			sample: true
		}).split('\n');
		expect(csv[1]).toBe('jenis,nama,teks,positif,netral,negatif,skor,label');
		expect(csv[2]).toBe('daerah,Surabaya Utara,152,28,50,74,-0.30,Negatif');
		expect(csv.at(-1)).toBe('aspek,"A, B",1,1,0,0,1.00,Data kurang');
	});
});

describe('HP: perlu perhatian & kalimat keluhan', () => {
	it('attentionList = daerah negatif, terendah dulu', () => {
		expect(attentionList(regions).map((r) => r.id)).toEqual(['surabaya-utara', 'sidoarjo', 'surabaya-timur']);
	});

	it('complaintInsight naik/turun/tetap', () => {
		expect(complaintInsight(trend, aspects)).toBe(
			'Keluhan naik dari 54 ke 80 per periode, terutama soal banjir.'
		);
		const c = (neg: number) => ({ counts: { pos: 0, neu: 0, neg } });
		expect(complaintInsight([c(9), c(4)], aspects)).toBe('Keluhan turun dari 9 ke 4 per periode.');
		// Aspek tanpa teks negatif tidak disebut sebagai penyebab.
		const praised = [{ name: 'Akses', counts: { pos: 9, neu: 0, neg: 0 } }];
		expect(complaintInsight([c(4), c(9)], praised)).toBe('Keluhan naik dari 4 ke 9 per periode.');
		expect(trendInsight([c(4), c(9)], praised)).toBe('Teks negatif naik dari 4 ke 9 per periode.');
		expect(complaintInsight([c(5), c(5)], [])).toBe('Keluhan tetap 5 per periode.');
		expect(complaintInsight([c(5)], [])).toBe('');
	});
});

describe('shapesBounds', () => {
	it('kotak batas dari [lng, lat]; undefined bila tanpa batas', () => {
		expect(
			shapesBounds([{ shape: [[[[112, -7], [113, -6.5]]]] }, { shape: [[[[111.5, -7.5]]]] }])
		).toEqual([
			[-7.5, 111.5],
			[-6.5, 113]
		]);
		expect(shapesBounds([{ shape: [] }])).toBeUndefined();
	});
});

describe('data sungguhan', () => {
	it('withData membuang daerah 0 teks', () => {
		const list = [
			{ id: 'a', counts: { pos: 0, neu: 0, neg: 0 } },
			{ id: 'b', counts: { pos: 1, neu: 0, neg: 0 } }
		];
		expect(withData(list).map((r) => r.id)).toEqual(['b']);
		expect(withData([])).toEqual([]);
	});

	it('overallCounts menjumlah daerah + tidak dikenali', () => {
		expect(overallCounts([{ counts: { pos: 2, neu: 1, neg: 0 } }], { pos: 1, neu: 0, neg: 3 })).toEqual({
			pos: 3,
			neu: 1,
			neg: 3
		});
		expect(overallCounts([], { pos: 0, neu: 2, neg: 0 })).toEqual({ pos: 0, neu: 2, neg: 0 });
	});

	it('textRegion', () => {
		const names = { '3573': 'Kota Malang' };
		expect(textRegion({ regionId: '3573', regionName: 'Malang' }, names)).toEqual({ name: 'Kota Malang', note: '' });
		expect(textRegion({ regionId: '', regionName: 'Jakarta' }, names)).toEqual({
			name: 'Jakarta',
			note: 'Daerah tidak dikenali'
		});
		expect(textRegion({ regionId: '', regionName: '  ' }, names)).toEqual({ name: '', note: 'Tanpa daerah' });
		expect(textRegion({ regionId: '' }, names)).toEqual({ name: '', note: 'Tanpa daerah' });
		expect(textRegion({ regionId: 'surabaya-utara' }, { 'surabaya-utara': 'Surabaya Utara' }).note).toBe('');
	});

	it('reportCsv menyebut data contoh hanya bila sample', () => {
		const c = { pos: 1, neu: 0, neg: 0 };
		const head = (sample: boolean) =>
			reportCsv([{ name: 'A', counts: c }], [], { area: 'Jawa Timur', period: 'P', sample }).split('\n')[0];
		expect(head(true)).toBe('# Ringkasan sentimen Jawa Timur (data contoh), P');
		expect(head(false)).toBe('# Ringkasan sentimen Jawa Timur, P');
	});

	it('textsSubtitle menyebut bila terpotong', () => {
		expect(textsSubtitle(12, 12, 12)).toBe('12 contoh teks');
		expect(textsSubtitle(5, 12, 12)).toBe('5 contoh teks');
		expect(textsSubtitle(2000, 2000, 2302)).toBe('2.000 teks terbaru dari 2.302');
		expect(textsSubtitle(40, 2000, 2302)).toBe('40 dari 2.000 teks terbaru (total 2.302)');
	});
});

describe('pemilih periode', () => {
	it('SUMMARY_PERIODS: urutan, kunci, dan label tetap', () => {
		expect(SUMMARY_PERIODS).toEqual([
			{ key: '30', label: '30 hari' },
			{ key: '90', label: '90 hari' },
			{ key: '365', label: '1 tahun' },
			{ key: 'semua', label: 'Semua' }
		]);
	});

	it('parsePeriod: kunci dikenal apa adanya, selain itu (termasuk kosong) → 30', () => {
		expect(parsePeriod('30')).toBe('30');
		expect(parsePeriod('90')).toBe('90');
		expect(parsePeriod('365')).toBe('365');
		expect(parsePeriod('semua')).toBe('semua');
		expect(parsePeriod(null)).toBe('30');
		expect(parsePeriod('')).toBe('30');
		expect(parsePeriod('7')).toBe('30');
		expect(parsePeriod('Semua')).toBe('30');
	});

	it('periodSpanLabel untuk teks "24 daerah · 30 hari"', () => {
		expect(periodSpanLabel('30', 30)).toBe('30 hari');
		expect(periodSpanLabel('90', 90)).toBe('90 hari');
		expect(periodSpanLabel('365', 365)).toBe('1 tahun');
		expect(periodSpanLabel('semua', 3765)).toBe('semua periode');
	});

	it('emptyPeriodText: satu kalimat per periode; "semua" tidak pernah kosong', () => {
		expect(emptyPeriodText('30')).toBe('Tidak ada teks dalam 30 hari terakhir. Pilih periode yang lebih panjang.');
		expect(emptyPeriodText('90')).toBe('Tidak ada teks dalam 90 hari terakhir. Pilih periode yang lebih panjang.');
		expect(emptyPeriodText('365')).toBe('Tidak ada teks dalam 1 tahun terakhir. Pilih periode yang lebih panjang.');
		expect(emptyPeriodText('semua')).toBeNull();
	});

	it('trendTitle: batang = ceil(hari / 6); ≤ 31 hari "per N hari", < 365 "per ±M bulan", lebih "per ±Y tahun"', () => {
		expect(trendTitle('30', 30)).toBe('Tren per 5 hari');
		expect(trendTitle('90', 90)).toBe('Tren per 15 hari');
		expect(trendTitle('365', 365)).toBe('Tren per ±2 bulan');
		expect(trendTitle('90', 186)).toBe('Tren per 31 hari');
		expect(trendTitle('90', 187)).toBe('Tren per ±1 bulan');
		// Semua: periodDays dari backend sudah kelipatan 6 (batang sama besar).
		expect(trendTitle('semua', 6)).toBe('Tren per 1 hari');
		expect(trendTitle('semua', 180)).toBe('Tren per 30 hari');
		expect(trendTitle('semua', 720)).toBe('Tren per ±4 bulan');
		expect(trendTitle('semua', 2190)).toBe('Tren per ±1 tahun');
		expect(trendTitle('semua', 4380)).toBe('Tren per ±2 tahun');
	});

	it('aspectSearch: semua aspek tanpa query, query lain tetap', () => {
		expect(aspectSearch('?periode=90', 'Legalitas tanah')).toBe('?periode=90&aspek=Legalitas+tanah');
		expect(aspectSearch('?periode=90&aspek=Banjir', 'Harga')).toBe('?periode=90&aspek=Harga');
		expect(aspectSearch('?aspek=Banjir', '')).toBe('');
	});

	it('emptyFilterText menyebut aspek dan periode', () => {
		expect(emptyFilterText('30', '')).toBe(emptyPeriodText('30'));
		expect(emptyFilterText('365', 'Banjir')).toBe(
			'Tidak ada teks yang menyebut banjir dalam 1 tahun terakhir. Pilih aspek lain atau periode yang lebih panjang.'
		);
		expect(emptyFilterText('semua', 'Banjir')).toBe('Tidak ada teks yang menyebut banjir. Pilih aspek lain.');
	});

	it('periodSearch: 30 tanpa query, lainnya ?periode=, query lain tetap', () => {
		expect(periodSearch(new URLSearchParams(''), '90')).toBe('?periode=90');
		expect(periodSearch(new URLSearchParams('periode=90'), '30')).toBe('');
		expect(periodSearch(new URLSearchParams('periode=90'), 'semua')).toBe('?periode=semua');
		expect(periodSearch(new URLSearchParams('x=1&periode=90'), '30')).toBe('?x=1');
		expect(periodSearch(new URLSearchParams('x=1'), '365')).toBe('?x=1&periode=365');
		expect(periodSearch('?periode=365', '90')).toBe('?periode=90');
		expect(periodSearch('', '30')).toBe('');
	});
});

describe('keepFilters (setelah ganti periode)', () => {
	const data = {
		regions: [
			{ id: 'a', counts: { pos: 2, neu: 0, neg: 0 } },
			{ id: 'b', counts: { pos: 0, neu: 0, neg: 0 } }
		],
		cloudWords: [{ lemma: 'banjir' }]
	};
	it('daerah yang masih punya teks dan kata yang masih ada tetap', () => {
		expect(keepFilters({ regionId: 'a', word: 'banjir' }, data)).toEqual({ regionId: 'a', word: 'banjir' });
	});
	it('daerah tanpa teks / tidak ada dan kata yang hilang dilepas', () => {
		expect(keepFilters({ regionId: 'b', word: 'macet' }, data)).toEqual({ regionId: undefined, word: undefined });
		expect(keepFilters({ regionId: 'zz' }, data)).toEqual({ regionId: undefined, word: undefined });
	});
	it('tanpa filter tetap tanpa filter', () => {
		expect(keepFilters({}, data)).toEqual({ regionId: undefined, word: undefined });
	});
});
