import test from 'node:test';
import assert from 'node:assert/strict';
import {formatTokens} from '../src/format';
import {resolveDropdownStyle} from '../src/components/ui/selectPosition';

test('Token display uses M and Chinese 亿 without changing accounting values',()=>{
  assert.equal(formatTokens(12_345_678),'12.35 M');
  assert.equal(formatTokens(126_000_000),'1.26 亿');
  assert.equal(formatTokens(126_000_000,'million'),'126 M');
  assert.equal(formatTokens(126_000_000,'yi'),'1.26 亿');
  assert.equal(formatTokens(126_000_000,'full'),'126,000,000');
  assert.equal(formatTokens(470,'million'),'0.00047 M');
  assert.equal(formatTokens(1,'yi'),'0.00000001 亿');
  assert.equal(formatTokens(0),'0');
  assert.equal(formatTokens(-1),'—');
});

test('official CPAMC dropdown stays inside a small viewport and opens upwards near bottom',()=>{
  const down=resolveDropdownStyle({left:20,right:320,top:100,bottom:140,width:300},680,800);
  assert.equal(down.left,20);assert.equal(down.top,146);assert.equal(down.width,300);
  const up=resolveDropdownStyle({left:600,right:800,top:690,bottom:730,width:200},680,760);
  assert.equal(up.bottom,76);assert.equal(up.left,472);assert.equal(up.maxHeight,240);
});
