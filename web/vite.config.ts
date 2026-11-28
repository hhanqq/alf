import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// core-components: CJS-входы делают require('*.css'), поэтому направляем импорты на ESM-сборки пакетов.
const esmAliases = [
    { find: /^@alfalab\/core-components\/([^/]+)$/, replacement: '@alfalab/core-components/$1/esm' },
    {
        find: /^@alfalab\/core-components\/([^/]+)\/(desktop|mobile)$/,
        replacement: '@alfalab/core-components/$1/esm/$2',
    },
];

// В разработке API — на localhost:8080 (docker compose); в сборке интерфейс встраивается в бинарник api.
export default defineConfig({
    plugins: [react()],
    resolve: { alias: esmAliases },
    server: {
        proxy: { '/api': process.env.API_URL ?? 'http://localhost:8080' },
    },
    build: { rollupOptions:{input:['index.html','telegram.html']}, outDir: 'dist', emptyOutDir: true, chunkSizeWarningLimit: 3000 },
});
