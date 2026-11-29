import React from 'react';
import { createRoot } from 'react-dom/client';

import { App } from './App';


// Тема corp подключается после компонентов: их CSS задаёт значения по умолчанию, тема их переопределяет.
import '@alfalab/core-components/themes/corp.css';
import './index.css';
import './ui5.css';
import './ui5-refinement.css';
import './layout-refinement.css';
import './content-scanability.css';
import './assistant-layout.css';
import './news-controls.css';
import './manual-events.css';
import './event-workspace.css';
import './bank-shell.css';
import './mobile-shell.css';
import './assistant-surface.css';
import './desktop-rounding.css';

createRoot(document.getElementById('root')!).render(
    <React.StrictMode>
        <App />
    </React.StrictMode>,
);
