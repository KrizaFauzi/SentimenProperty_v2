<script lang="ts">
	import ResetPasswordPage from '#lib/features/auth/ResetPasswordPage.svelte';
</script>

<svelte:head>
	<title>Atur ulang kata sandi — Sentimen Properti</title>
	<meta name="description" content="Buat kata sandi baru akun Sentimen Properti." />
	<!-- URL halaman ini memuat token atur ulang: jangan kirim lewat header Referer. -->
	<meta name="referrer" content="no-referrer" />
</svelte:head>

<!-- Tanpa signedInRedirect(): tautan dari email tetap bisa dipakai saat sedang masuk sebagai akun lain. -->
<ResetPasswordPage />
