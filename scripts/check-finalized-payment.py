#!/usr/bin/env python3
"""Read-only receipt inclusion check. Does not sign or broadcast anything."""
import argparse
import hashlib
import json
import urllib.parse
import urllib.request

GENESIS = '7b7c7b93a0454cf907b400703e67691394db8558bb07d470af3d0ac510d91904'

def norm(value):
    return value.lower().removeprefix('0x')

def fetch(url, data=None):
    request = urllib.request.Request(url, data=data, headers={'Content-Type': 'application/json'})
    with urllib.request.urlopen(request, timeout=20) as response:
        return json.load(response)

def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--api', required=True, help='Full pool payments endpoint, e.g. http://127.0.0.1:20000/api/payments')
    p.add_argument('--rpc', default='http://127.0.0.1:9944')
    p.add_argument('--address', required=True)
    p.add_argument('--hash', required=True, help='Expected payout extrinsic hash')
    p.add_argument('--amount-atomic', required=True, type=int)
    a = p.parse_args()
    if a.amount_atomic <= 0 or len(bytes.fromhex(norm(a.hash))) != 32:
        p.error('positive amount and 32-byte hash required')
    def rpc(method, params):
        result = fetch(a.rpc, json.dumps({'jsonrpc':'2.0','id':1,'method':method,'params':params}).encode())
        if 'error' in result or 'result' not in result:
            raise RuntimeError(result)
        return result['result']
    if norm(rpc('chain_getBlockHash',[0])) != GENESIS:
        raise RuntimeError('wrong mainnet genesis')
    sep = '&' if '?' in a.api else '?'
    ledger = fetch(a.api + sep + urllib.parse.urlencode({'address':a.address}))
    if norm(ledger.get('genesis','')) != GENESIS or ledger.get('decimals') != 18:
        raise RuntimeError('pool ledger network mismatch')
    matches = [r for r in ledger.get('paid',[]) if norm(r['hash']) == norm(a.hash)]
    if len(matches) != 1:
        raise RuntimeError('expected exactly one paid receipt')
    receipt = matches[0]
    amount = sum(int(o['amount']) for o in receipt['outputs'] if o['address']==a.address)
    if amount != a.amount_atomic:
        raise RuntimeError('receipt amount mismatch')
    height = int(receipt['height'])
    finalized = rpc('chain_getFinalizedHead',[])
    if height > int(rpc('chain_getHeader',[finalized])['number'],16):
        raise RuntimeError('receipt not finalized')
    block_hash = rpc('chain_getBlockHash',[height])
    block = rpc('chain_getBlock',[block_hash])['block']
    indices = [i for i,x in enumerate(block['extrinsics']) if hashlib.blake2b(bytes.fromhex(norm(x)),digest_size=32).hexdigest()==norm(a.hash)]
    if len(indices)!=1:
        raise RuntimeError('extrinsic not uniquely included in canonical block')
    print(json.dumps({'status':'FINALIZED_INCLUSION_AND_POOL_RECEIPT_MATCH','height':height,'blockHash':block_hash,'extrinsicIndex':indices[0],'amountAtomic':str(amount),'eventVerification':'REQUIRED: independently check ExtrinsicSuccess and exact transfer events'},indent=2))

if __name__=='__main__':
    main()
