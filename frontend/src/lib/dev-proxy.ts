// Proxy `/api` di vite dev (`make dev`): backend memakai X-Real-IP untuk rate limit per IP, jadi nilai kiriman
// klien tidak boleh diteruskan apa adanya. Sama dengan nginx `make up` (X-Real-IP $remote_addr).

interface IncomingRequest {
	headers: Record<string, string | string[] | undefined>;
	socket: { remoteAddress?: string };
}

// Dipanggil lewat `bypass` proxy vite (sebelum request diteruskan); mengembalikan undefined = tetap diproksikan.
export function pinRealIp(req: IncomingRequest): undefined {
	const ip = req.socket.remoteAddress;
	if (ip) req.headers['x-real-ip'] = ip;
	else delete req.headers['x-real-ip'];
	return undefined;
}
