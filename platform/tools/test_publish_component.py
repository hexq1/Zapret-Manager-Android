import unittest
import tempfile, json, zipfile, hashlib
from pathlib import Path
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives import serialization
from publish_component import merged_items, signed_package

class PublishPlan(unittest.TestCase):
    def test_single_component_preserves_others(self):
        old=[{'ID':'a','Revision':3},{'ID':'b','Revision':2}]
        new={'ID':'a','Revision':4};result=merged_items(old,new)
        self.assertEqual(result,[new,old[1]])
        self.assertEqual(old[0]['Revision'],3)
    def test_no_downgrade_or_reuse(self):
        for rev in [1,3]:
            with self.assertRaises(ValueError):merged_items([{'ID':'a','Revision':3}],{'ID':'a','Revision':rev})

    def test_signed_payload_tamper_and_unknown_publisher(self):
        key=Ed25519PrivateKey.generate();pub=key.public_key().public_bytes(serialization.Encoding.Raw,serialization.PublicFormat.Raw)
        content=b'local validator fixture'
        meta={'ID':'fixture','Revision':1,'Version':'1-dev','Publisher':pub.hex(),'Files':{'bin/control':hashlib.sha256(content).hexdigest()}}
        raw=json.dumps(meta).encode()
        with tempfile.TemporaryDirectory() as d:
            path=Path(d)/'fixture.zip'
            def write(data):
                with zipfile.ZipFile(path,'w') as z:
                    z.writestr('manifest.json',raw);z.writestr('manifest.sig',key.sign(raw));z.writestr('bin/control',data)
            write(content);self.assertEqual(signed_package(path,pub)['Revision'],1)
            write(b'tampered')
            with self.assertRaises(ValueError):signed_package(path,pub)
            write(content)
            with self.assertRaises(ValueError):signed_package(path,bytes(32))

if __name__=='__main__':unittest.main()
