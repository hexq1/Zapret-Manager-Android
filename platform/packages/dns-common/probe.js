    function diagnostics(){
        const rows=E('div',{role:'status'});
        const test=E('button',{class:'cbi-button',click:async()=>{
            if(test.disabled)return;
            test.disabled=true;
            rows.textContent='Проверяем ответы DNS…';
            try{
                const r=await api.call('probe');
                if(r.error){rows.textContent=r.error;return}
                rows.replaceChildren(...r.checks.map(x=>row(x.Network,x.Status)));
            }catch{rows.textContent='Не удалось проверить локальный DNS.'}
            finally{test.disabled=false}
        }},'Проверить DNS');
        return E('div',{},[E('hr'),E('p',{class:'zm-hint'},
            'По кнопке отправляются запросы A для example.org через локальный DNS по UDP и TCP. Ответ может быть из кеша.'),test,rows]);
    }
