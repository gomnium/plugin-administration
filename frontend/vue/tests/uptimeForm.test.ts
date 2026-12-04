import test from 'node:test'
import assert from 'node:assert/strict'
import {blank,fieldErrors} from '../uptimeForm.ts'

test('HTTPS shows a URL error and only enables saving when all fields pass',()=>{
 const draft={...blank(),Kind:'https',Name:'test',Target:'www.google.at'}
 const errors=()=>fieldErrors(draft,'',null,[])
 assert.deepEqual(Object.keys(errors()),['Target'])
 assert.match(errors().Target,/https:\/\//)
 draft.Target='http://www.google.at'
 assert.ok(errors().Target)
 draft.Target='https://www.google.at'
 assert.deepEqual(errors(),{})
 draft.Timeout=0
 assert.deepEqual(Object.keys(errors()),['Timeout'])
})
