export type RoleId = 'entrepreneur' | 'accountant' | 'treasurer' | 'boss';
export type CompanyId = 'smart' | 'special';
export const roles = [
  { id: 'entrepreneur', name: 'ИП', description: 'Упрощённый интерфейс для быстрого доступа к операциям' },
  { id: 'accountant', name: 'Бухгалтер', description: 'Идеально для работы с платежами и отчётностью' },
  { id: 'treasurer', name: 'Казначей', description: 'Акцент на аналитике и управлении финансами' },
  { id: 'boss', name: 'Босс', description: 'Никакой операционки, только самое важное' },
] as const;
export const companies = {
  smart: { name: 'ООО «Умные и свободные»', user: 'Набокова А.В.', balance: '5 870 500,32', image: 'company-smart.png', accountLabel: 'Рублёвый счёт', accountHint: '·· 2718', cardLabel: 'Business One', cardHint: '·· 0363' },
  special: { name: 'АО «Спешл Текнолоджис»', user: 'Набокова А.В.', balance: '5 750 300 800,55', image: 'company-special.png', accountLabel: 'Счета', accountHint: '4 в рублях, 2 в валюте', cardLabel: 'Бизнес-карты', cardHint: '4 карты' },
} as const;
export const asset = (name: string) => `./assets/${name}`;
export const roleFor = (id: RoleId) => roles.find(r => r.id === id)!;
export const sources = {
  login: { time: '00:06', frame: 'login' }, roles: { time: '00:16', frame: 'roles' },
  accountant: { time: '00:30', frame: 'accountant' }, treasurer: { time: '00:36', frame: 'treasurer' },
  loyalty: { time: '00:31.25', frame: 'loyalty' }, menu: { time: '00:32', frame: 'role-menu' },
  multibank: { time: '00:38.75', frame: 'multibank' }, analytics: { time: '00:40.50', frame: 'analytics' }, operations: { time: '00:42', frame: 'operations' },
};
