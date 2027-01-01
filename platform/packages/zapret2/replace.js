            let current=active;
            async function replace(profile){
                select.value=current;
                if(busy||settling||drag)return;
                busy=true;
                draw();
                try {
                    const ok=await zm.ask(profile?'Заменить текущую стратегию на «'+profile+'»?':'Восстановить исходные блоки выбранного шаблона?');
                    if(!ok||api.signal.aborted)return;
                    const res=profile?await api.call('select',profile):await api.call('restore');
                    if(res.error){say(res.error,true);return;}
                    current=select.value=res.active;
                    editName=null; editOrig=editText=query=search.value='';
                    say('Параметры проверены и сохранены.');
                    await load(true);
                    if(view.z2EditorLoad)view.z2EditorLoad();
                } finally {busy=false;draw();}
            }
            select.onchange=()=>replace(select.value);
            function restoreDefault(){return replace(null);}
