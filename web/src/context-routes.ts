/** Company/role-bound IDs never survive a context change implicitly. */
export function routeAfterContextChange(hash:string):string {
    const [path]=hash.split('?');
    const page=path.split('/')[1]??'';
    if(page==='companies'||page==='bank-material')return '#/analytics';
    if(['assistant','report','calendar','news','saved','profile','metrics','analytics'].includes(page))return `#/${page}`;
    if(page==='bank')return path;
    return '#/';
}
