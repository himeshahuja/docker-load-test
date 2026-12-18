import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { existsSync, statSync } from 'node:fs';

// The engine's size, for the download bar (the server may send it compressed).
const wasm = 'public/loadtest.wasm';
const wasmBytes = existsSync(wasm) ? statSync(wasm).size : 20e6;

// Served from https://himeshahuja.github.io/docker-load-test/
export default defineConfig({
  base: '/docker-load-test/',
  plugins: [react()],
  define: { __WASM_BYTES__: JSON.stringify(wasmBytes) },
  // The payloads are read from ../configs, outside this folder.
  server: { fs: { allow: ['..'] } },
});
