import React from 'react';
import { createRoot } from 'react-dom/client';

import { App } from './App';

import '@fontsource-variable/inter';

// Тема corp подключается после компонентов: их CSS задаёт значения по умолчанию, тема их переопределяет.
import '@alfalab/core-components/themes/corp.css';
import './index.css';

createRoot(document.getElementById('root')!).render(
    <React.StrictMode>
        <App />
    </React.StrictMode>,
);
