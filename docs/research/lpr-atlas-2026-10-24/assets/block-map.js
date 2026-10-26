/* Content-sized, editable SVG mind maps for long Russian explanations. */
window.BlockMap = (() => {
  const esc = s => String(s ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const canvas = document.createElement('canvas'), ctx = canvas.getContext('2d');
  const W=1600, PAD=42, CW=600, GAP=48, HUB=220, LX=PAD, CX=PAD+CW+GAP, RX=CX+HUB+GAP;
  function wrap(value, size, width, weight='normal') {
    ctx.font=`${weight} ${size}px Arial`;
    const out=[];
    for (const paragraph of String(value??'').replace(/\*\*/g,'').split('\n')) {
      if (!paragraph.trim()) { out.push(''); continue; }
      let line='';
      for (const word of paragraph.trim().split(/\s+/)) {
        const candidate=line?line+' '+word:word;
        if (line && ctx.measureText(candidate).width>width) { out.push(line); line=word; }
        else line=candidate;
      }
      if(line)out.push(line);
    }
    return out;
  }
  function textLines(lines,x,y,size=18,color='#24262b',weight='normal',line=27) {
    return `<text x="${x}" y="${y}" fill="${color}" font-size="${size}" font-weight="${weight}">`+
      lines.map((s,i)=>`<tspan x="${x}" y="${y+i*line}">${esc(s)}</tspan>`).join('')+'</text>';
  }
  function measure(card) {
    const title=wrap(card.title,21,CW-48,'bold'), body=wrap(card.text,18,CW-48);
    return {...card,titleLines:title,bodyLines:body,height:Math.max(220,28+title.length*30+16+body.length*27+27)};
  }
  function render(container, role, plain, sources=[]) {
    const about=wrap(plain.about,20,W-2*PAD), header=112+about.length*30;
    const byKey=Object.fromEntries(plain.cards.map(c=>[c.key,c]));
    const left=['pains','jobs','workflow','product'].map(k=>measure(byKey[k]));
    const right=['time','importance','losses','limits'].map(k=>measure(byKey[k]));
    const colH=a=>a.reduce((s,c)=>s+c.height,0)+22*(a.length-1);
    const bodyHeight=Math.max(colH(left),colH(right)), y0=header+22;
    const hubLines=wrap(plain.title,26,HUB-42,'bold'), hubH=hubLines.length*36+144;
    const hubY=y0+(bodyHeight-hubH)/2, hubMid=hubY+hubH/2;
    let content='',links='';
    function column(cards,x,isLeft) {
      let y=y0;
      for(const c of cards) {
        const cy=y+c.height/2;
        links+=isLeft?`<path d="M ${x+CW} ${cy} C ${x+CW+28} ${cy} ${CX-28} ${hubMid} ${CX} ${hubMid}"/>`:
          `<path d="M ${CX+HUB} ${hubMid} C ${CX+HUB+28} ${hubMid} ${x-28} ${cy} ${x} ${cy}"/>`;
        content+=`<g data-card="${esc(c.key)}"><rect x="${x}" y="${y}" width="${CW}" height="${c.height}" rx="12" fill="#ffffff" stroke="#dce1e6"/>`+
          textLines(c.titleLines,x+24,y+39,21,'#24262b','bold',30)+
          textLines(c.bodyLines,x+24,y+39+c.titleLines.length*30+16,18,'#343a43','normal',27)+'</g>';
        y+=c.height+22;
      }
    }
    column(left,LX,true);column(right,RX,false);
    const footY=y0+bodyHeight+44;
    const note='Портрет составлен по открытым источникам. Примеры из публикаций, наши выводы и предположения различаются в полной карточке. Потери и экономия нашего сервиса не измерены.';
    const notes=wrap(note,16,W-2*PAD), sourceText='Источники: '+sources.map(s=>s.id).join(' · '), H=footY+notes.length*24+74;
    const svg=`<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" font-family="Arial, sans-serif" role="img" aria-label="${esc(plain.title)}: подробная карта решений, времени и потерь"><title>${esc(plain.title)} — подробный портрет роли</title>`+
      `<rect width="${W}" height="${H}" fill="#f3f4f6"/>`+
      textLines([plain.title],PAD,63,38,'#24262b','bold',46)+
      textLines(about,PAD,110,20,'#626c78','normal',30)+
      `<g fill="none" stroke="#bfc6ce" stroke-width="1.7">${links}</g>`+content+
      `<rect x="${CX}" y="${hubY}" width="${HUB}" height="${hubH}" rx="14" fill="#24262b"/>`+
      textLines(hubLines,CX+21,hubY+43,26,'#ffffff','bold',36)+
      textLines(wrap('Какое решение может изменить внешнее событие?',18,HUB-42),CX+21,hubY+58+hubLines.length*36,18,'#d1d5dc','normal',27)+
      textLines(notes,PAD,footY,16,'#66717c','normal',24)+textLines([sourceText],PAD,footY+notes.length*24+22,15,'#66717c','normal',22)+'</svg>';
    container.innerHTML=svg;
    return {svg,height:H,width:W,cardCount:8};
  }
  return {render};
})();
