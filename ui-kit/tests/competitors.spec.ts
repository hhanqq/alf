import { expect, test } from '@playwright/test';

test('вкладка конкурентов сравнивает компании и переключает их публикации', async ({page}) => {
    await page.goto('/iframe.html?id=project-feed-analytics--overview&viewMode=story');
    const tab = page.getByRole('tab', {name:'Конкуренты',exact:true});
    await expect(tab).toHaveAttribute('aria-selected','true');
    await tab.press('Home');
    await expect(page.getByRole('tab',{name:'Для компании'})).toBeFocused();
    await page.keyboard.press('ArrowLeft');
    await expect(tab).toBeFocused();
    await page.getByText('Сравнить упоминания',{exact:false}).first().click();
    const initial = page.getByRole('region',{name:'Публикации о компании Северная линия'});
    await expect(initial).toContainText('3 публикации');
    await expect(initial.locator('li')).toHaveCount(3);
    await page.getByRole('button',{name:/Портовый парк/}).click();
    const other = page.getByRole('region',{name:'Публикации о компании Портовый парк'});
    await expect(other.locator('li')).toHaveCount(1);
    await expect(other).toContainText('договорились о совместных поставках');
    await expect(initial).toHaveCount(0);
    await page.getByRole('button',{name:/Восточный терминал/}).click();
    await expect(page.getByText(/упоминаний в отслеживаемых источниках пока нет/)).toBeVisible();
});
test('пустой список подписок и мобильная версия',async ({page}) => {
    await page.goto('/iframe.html?id=project-feed-analytics--empty&viewMode=story');
    await expect(page.getByText('Пока нет конкурентов для сравнения')).toBeVisible();
    await page.setViewportSize({width:320,height:720});
    await page.goto('/iframe.html?id=project-feed-analytics--narrow&viewMode=story');
    await page.getByText('Сравнить упоминания',{exact:false}).first().click();
    await page.getByRole('button',{name:/Портовый парк/}).click();
    await expect(page.getByRole('region',{name:'Публикации о компании Портовый парк'})).toBeVisible();
    expect(await page.evaluate(()=>document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
});

test('ЛПР сразу видит последствие, может сохранить событие и проверить свой денежный сценарий', async ({page}) => {
    await page.goto('/iframe.html?id=project-feed-analytics--overview&viewMode=story');
    const brief = page.getByRole('region',{name:'Главное для вашей компании'});
    await expect(brief.getByText(/расходы на хранение могут вырасти/i)).toBeVisible();
    const save = brief.getByRole('button',{name:'Сохранить событие'});
    await save.click();
    await expect(brief.getByRole('button',{name:'Сохранено'})).toHaveAttribute('aria-pressed','true');
    await brief.getByText('Посчитать в рублях',{exact:true}).click();
    await brief.getByLabel('Сумма за период, ₽').fill('200000');
    await brief.getByLabel('Изменение, %').fill('5');
    await expect(brief.getByRole('status')).toHaveText(/10\s000\s₽/);
    await brief.getByLabel('Изменение, %').fill('-2,5');
    await expect(brief.getByRole('status')).toHaveText(/[-−]5\s000\s₽/);
    await brief.getByLabel('Сумма за период, ₽').fill('');
    await expect(brief.getByRole('status')).not.toContainText('5');
});

test('возможность и неизвестное условие ведут к разным выводам', async ({page}) => {
    await page.goto('/iframe.html?id=project-feed-analytics--opportunity&viewMode=story');
    await expect(page.getByText(/могут сократить ваши расходы/)).toBeVisible();
    await page.getByRole('link',{name:'Разобрать влияние'}).click();
    await expect(page.getByRole('heading',{name:/Северная линия и Портовый парк/})).toBeVisible();
    await page.goto('/iframe.html?id=project-feed-analytics--missing-condition&viewMode=story');
    await expect(page.getByText(/Уточните, действует ли фиксированная цена/)).toBeVisible();
    await expect(page.getByText('Возможный риск',{exact:true})).toHaveCount(0);
});
