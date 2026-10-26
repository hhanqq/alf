export interface NewsContentMetadata {
    content_scope?: string;
    content_origin?: string;
    content_status?: string;
    content_truncated?: boolean;
}

/** Availability of this source, without claiming what an older report read. */
export function sourceContentLabel(source: NewsContentMetadata & {kind: string}): string | null {
    if (source.kind !== 'news' || !source.content_scope) return null;
    if (source.content_origin === 'user') return 'Описание пользователя; внешняя проверка не выполнена';
    if (source.content_truncated) return 'Текст получен не целиком';
    if (source.content_status === 'restricted') return 'Доступ к полному тексту ограничен';
    if (source.content_status === 'unavailable') return 'Оригинал недоступен; сохранённые сведения доступны ниже';
    if (source.content_scope === 'full' && source.content_status === 'available') return 'Доступен полный текст публикации';
    if (source.content_scope === 'snippet') return 'Доступны заголовок и краткий фрагмент';
    if (source.content_scope === 'partial') return 'Доступна часть текста публикации';
    return 'Полнота текста публикации не подтверждена';
}
