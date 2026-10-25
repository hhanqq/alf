/** UI contracts, not backend DTOs. Map the real API explicitly at the boundary. */
export type Importance = 'high' | 'medium' | 'low';
export type InsightKind = 'risk' | 'opportunity' | 'watch';
export type EvidenceStatus = 'supported' | 'partial' | 'conflicting' | 'unavailable';
export type ViewState = 'ready' | 'loading' | 'empty' | 'error' | 'partial' | 'no-access';
export type Company = { id: string; name: string; description: string };
export type Source = {
  id: string; publisher: string; title: string; kind: 'primary' | 'bank' | 'media';
  publishedAt: string; url?: string; authority: { label: string; reason: string; status?: 'assessed'|'unassessed'; assessedAt?: string; topic?: string };
  supports: string; availability: 'available' | 'unavailable';
};
export type Insight = {
  id: string; companyId: string; kind: InsightKind; importance: Importance;
  title: string; summary: string; relevance: string; companyBasis: string;
  eventAt: string; publishedAt: string; analyzedAt: string;
  freshness: 'current' | 'updated' | 'superseded'; evidence: EvidenceStatus;
  applicability?: { status: 'relevant'|'needs-review'|'not-relevant'; reason: string; reviewedAt: string };
  deadline?: { date: string; reason: string; origin?: 'source'|'internal-plan'|'model-proposal' };
  chain: { title: string; description: string; origin: 'event' | 'company' | 'inference' }[];
  unknowns: string[]; advice: { title: string; reason: string; horizon: string };
  sources: Source[]; bankView?: { text: string; document: string; asOf: string; condition: string };
};
export type ChatMessage = { id: string; role: 'user' | 'assistant'; text: string; sourceIds?: string[] };
export const kindLabels: Record<InsightKind,string> = { risk: 'Риск', opportunity: 'Возможность', watch: 'Стоит проверить' };
export const importanceLabels: Record<Importance,string> = { high: 'Высокая важность', medium: 'Средняя важность', low: 'Невысокая важность' };
export const evidenceLabels: Record<EvidenceStatus,string> = { supported: 'Есть основания', partial: 'Нужны дополнительные данные', conflicting: 'Источники расходятся', unavailable: 'Текст источника недоступен' };
export function dateLabel(value: string) { return new Intl.DateTimeFormat('ru-RU', { day: 'numeric', month: 'long', timeZone: 'UTC' }).format(new Date(value)); }

