"""Create isolated development fixtures. No signing material is written to disk."""
import json
from pathlib import Path
import sys
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
sys.path.insert(0,str(Path(__file__).resolve().parents[1]/'tools'))
from package import package

dest=Path(sys.argv[1])
dest.mkdir(parents=True,exist_ok=True)
key=Ed25519PrivateKey.generate()
payload={'bin/control':Path(__file__).with_name('control').read_bytes()}
records=[]
for ident,name,v in [('probe','Проба',1),('probe','Проба',2),('child','Спутник',1),('rival','Переключатель',1)]:
    desc='Локальный процесс sleep. Сеть и правила Android не изменяются.'
    title=name if v==1 else 'Проба · новая страница'
    pages=[dict(Title=title,Body=desc,Icon='activity',Actions={'inspect':'Показать настройки'},
                Translations={'en':{'Title':ident+' v'+str(v),'inspect':'Show settings'}})]
    if v==2:pages.append(dict(Title='Вторая вкладка',Icon='bolt',Body='Добавлена вместе с версией 2.'))
    p=dict(Schema=1,API=1,MinManager=1,ID='test_'+ident,Name=name,Description=desc,License='GPL-3.0-only',
        Publisher=key.public_key().public_bytes_raw().hex(),ABI='any',MinSDK=30,Version=f'{v}.0',Revision=v,
        Core='system sleep',RPC=['inspect'],Pages=pages,Settings={'note':'demo'},
        Dependencies={'test_probe':1} if ident=='child' else {},
        Modes={'local':[], 'exclusive':['dns'], 'broken':['dns']},
        DefaultMode='local' if ident=='child' else 'exclusive')
    if ident=='probe':p['Required']=['note']
    path=dest/f'{ident}-{v}.zip'
    item=package(p,payload,key.sign,path)
    if ident!='probe' or v==2:records.append(dict(item,URL=path.name))
(dest/'catalog.json').write_text(json.dumps(records,ensure_ascii=False,indent=2))
