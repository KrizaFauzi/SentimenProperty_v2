import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createConfirm } from './confirm';

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe('createConfirm', () => {
	it('klik pertama hanya menyiagakan, klik kedua pada id sama mengonfirmasi', () => {
		const onChange = vi.fn();
		const c = createConfirm({ timeout: 4000, onChange });
		expect(c.press('a')).toBe(false);
		expect(onChange).toHaveBeenLastCalledWith('a');
		expect(c.press('a')).toBe(true);
		expect(onChange).toHaveBeenLastCalledWith(null);
	});

	it('siaga batal sendiri setelah timeout, klik berikutnya mulai dari awal', () => {
		const onChange = vi.fn();
		const c = createConfirm({ timeout: 4000, onChange });
		c.press('a');
		vi.advanceTimersByTime(3999);
		expect(onChange).toHaveBeenLastCalledWith('a');
		vi.advanceTimersByTime(1);
		expect(onChange).toHaveBeenLastCalledWith(null);
		expect(c.press('a')).toBe(false);
	});

	it('klik pada id lain memindahkan siaga, tidak mengonfirmasi', () => {
		const onChange = vi.fn();
		const c = createConfirm({ timeout: 4000, onChange });
		c.press('a');
		expect(c.press('b')).toBe(false);
		expect(onChange).toHaveBeenLastCalledWith('b');
		expect(c.press('a')).toBe(false);
	});

	it('siaga ulang memulai hitungan timeout dari awal', () => {
		const onChange = vi.fn();
		const c = createConfirm({ timeout: 4000, onChange });
		c.press('a');
		vi.advanceTimersByTime(3000);
		c.press('b');
		vi.advanceTimersByTime(3000);
		expect(onChange).toHaveBeenLastCalledWith('b');
		vi.advanceTimersByTime(1000);
		expect(onChange).toHaveBeenLastCalledWith(null);
	});

	it('cancel membatalkan siaga dan timer-nya', () => {
		const onChange = vi.fn();
		const c = createConfirm({ timeout: 4000, onChange });
		c.press('a');
		c.cancel();
		expect(onChange).toHaveBeenLastCalledWith(null);
		expect(c.press('a')).toBe(false);
		onChange.mockClear();
		c.cancel();
		vi.advanceTimersByTime(10000);
		expect(onChange).toHaveBeenCalledTimes(1);
		expect(onChange).toHaveBeenLastCalledWith(null);
	});
});
