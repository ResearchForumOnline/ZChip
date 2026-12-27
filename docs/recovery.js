"use strict";

// Standalone implementation of one ZCGGUF01 geometry. No file, network
// or persistence APIs. The two pins come from the Go CLI fixture run.
(() => {
  const original = "47e1093b176cd2fe6e2fdf2786f63c26fd94f7389695c0c24c037402695fd091";
  const record = "aa6ef999cfa61b45557ab84c9e273fae0cb0a74a010600b564c63d4e23b38ed4";
  const B = 65536, N = 512, L = 4, bytes = N * B, start = 16 + N * 32;
  const patterns = {
    one: [[8],"Block 8 has one missing contribution in lane A."],
    burst: [[8,9,10,11],"Blocks 8, 9, 10 and 11 lie in four different lanes."],
    scatter: [[8,13,18],"Blocks 8, 13 and 18 fall in lanes A, B and C."],
    collision: [[8,12],"Blocks 8 and 12 both use lane A. Can one XOR sum recover both?"]
  };
  function check(ok, message) { if (!ok) throw new Error(message); }
  async function hash(view) {
    return new Uint8Array(await globalThis.crypto.subtle.digest("SHA-256", view));
  }
  function hex(data) { return Array.from(data,x => x.toString(16).padStart(2,"0")).join(""); }
  function same(a,b) { return a.length===b.length && a.every((v,i)=>v===b[i]); }
  function sample() {
    const data = new Uint8Array(bytes), w = new DataView(data.buffer);
    data.set([71,71,85,70]); w.setUint32(4,3,true); w.setUint32(8,1,true);
    w.setUint32(24,4,true); data.set([100,101,109,111],32);
    w.setUint32(36,1,true); w.setUint32(40,(bytes-64)/4,true);
    for (let i=0; i<(bytes-64)/4; i++) {
      w.setUint32(64+i*4,0x3f000000 | (Math.imul(i,2654435761) >>> 9),true);
    }
    return data;
  }
  const block = (v,i) => v.subarray(i*B,(i+1)*B);
  const stored = (s,i) => s.subarray(16+i*32,48+i*32);
  function xor(a,b) {
    const dst = new Uint32Array(a.buffer,a.byteOffset,B/4);
    const src = new Uint32Array(b.buffer,b.byteOffset,B/4);
    for (let j=0;j<dst.length;j++) dst[j] ^= src[j];
  }
  async function walk(data,visit) {
    for (let i=0;i<N;i+=16) {
      const sums=await Promise.all(Array.from({length:16},(_,k)=>hash(block(data,i+k))));
      for (let k=0;k<16;k++) visit(i+k,sums[k]);
    }
  }
  async function protect(data) {
    check(data.length===bytes,"Wrong sample size");
    const pin = await hash(data);
    check(hex(pin)===original,"Generated file did not match the reference.");
    const s=new Uint8Array(start+L*B+64);
    s.set([90,67,71,71,85,70,48,49]); // ZCGGUF01
    new DataView(s.buffer).setUint32(8,bytes,true);
    const parity=s.subarray(start,start+L*B);
    await walk(data,(i,sum)=>{
      stored(s,i).set(sum);
      xor(block(parity,i%L),block(data,i));
    });
    s.set(pin,s.length-64);
    s.set(await hash(s.subarray(0,s.length-32)),s.length-32);
    check(hex(await hash(s))===record,"Record differs from ZChip Code.");
    return s;
  }
  // This routine only has the damaged bytes and their recovery record.
  // It receives neither fault coordinates nor a second reference model.
  async function restore(data,s) {
    check(data.length===bytes && hex(await hash(s))===record,"Recovery record or size mismatch.");
    const damaged=hex(await hash(data)), parity=s.slice(start,start+L*B);
    const losses=[], hits=new Array(L).fill(0);
    await walk(data,(i,sum)=>{
      if (same(sum,stored(s,i))) xor(block(parity,i%L),block(data,i));
      else { losses.push(i); hits[i%L]++; }
    });
    if (hits.some(n=>n>1)) return {damaged,losses,restored:null,blocked:hits.filter(n=>n>1).length};
    for (const i of losses) {
      check(same(await hash(block(parity,i%L)),stored(s,i)),"A reconstructed block failed verification.");
    }
    // Only this disposable in-memory model is modified.
    for (const i of losses) block(data,i).set(block(parity,i%L));
    const restored=hex(await hash(data));
    check(restored===original,"Whole-file verification failed.");
    return {damaged,losses,restored,blocked:0};
  }
  async function experiment(name,step=()=>{}) {
    const data=sample();
    const s=await protect(data);
    step();
    for (const i of patterns[name][0]) {
      const b=block(data,i);
      for (let p=0;p<B;p++) b[p]^=90;
    }
    const r=await restore(data,s);
    check(same(r.losses,patterns[name][0]),"Detected damage disagrees with the selected test.");
    return {...r,original,record,sideBytes:s.length};
  }
  if (typeof module==="object" && module.exports) {
    module.exports={patterns,experiment,sample,protect,restore};
    return;
  }
  const byId=id=>document.getElementById(id);
  const controls=Array.from(document.querySelectorAll("#choices button"));
  const supported=!!globalThis.crypto?.subtle;
  let active="burst",busy=false;
  function result(state,title,message) {
    byId("status").parentElement.dataset.result=state;
    byId("status").textContent=title;
    byId("outcome").textContent=message;
  }
  function draw(list,done) {
    const map=byId("map");
    map.replaceChildren();
    for (const label of ["A","B","C","D"]) {
      const span=document.createElement("span");
      span.textContent="Lane "+label; span.className="lane"; map.append(span);
    }
    for (let i=0;i<32;i++) {
      const span=document.createElement("span");
      span.textContent=String(i).padStart(2,"0");
      if(list.includes(i)) {
        span.className=done?"fixed":"fault";
        span.textContent+=done?" ✓":" ×";
      }
      map.append(span);
    }
  }
  function select(name) {
    if(busy) return;
    active=name;
    const [list,desc]=patterns[name];
    controls.forEach(btn=>btn.setAttribute("aria-pressed",String(btn.dataset.case===name)));
    byId("plan").textContent=desc;
    byId("count").textContent=list.length+(list.length===1?" block":" blocks");
    byId("original").textContent=original;
    for (const id of ["side","damaged","restored"]) byId(id).textContent="Pending";
    draw(list,false);
    if(supported) result("ready","Ready to test","The test builds a recovery record, changes the selected bytes and checks the full result.");
    else result("error","Verification unavailable","Use an HTTPS browser with Web Crypto to run this experiment.");
  }
  for (const b of controls) b.addEventListener("click",()=>select(b.dataset.case));
  byId("run").addEventListener("click",async()=>{
    if (busy || !supported) return;
    busy=true;
    for (const b of [byId("run"),...controls]) b.disabled=true;
    for (const id of ["side","damaged","restored"]) byId(id).textContent="Pending";
    draw(patterns[active][0],false);
    result("working","Building the recovery file","Checking the complete sample against the published digest.");
    try {
      await new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve)));
      const r=await experiment(active,()=>result("working","Checking all 512 blocks","Identifying the damaged bytes and checking each lane."));
      byId("side").textContent=r.record;
      byId("damaged").textContent=r.damaged;
      byId("restored").textContent=r.restored||"No output created";
      draw(r.losses,!!r.restored);
      if (r.blocked) result("blocked","Repair refused","Both damaged blocks need the same parity block. The test produced no replacement. A backup would be needed.");
      else result("restored",r.losses.length+(r.losses.length===1?" block restored":" blocks restored"),"The complete 32 MiB file matches its original SHA-256. The recovery record used 278,608 bytes.");
    } catch (e) {
      result("error","Verification stopped",e.message||"No verified output is available.");
    } finally {
      busy=false;
      for (const b of [byId("run"),...controls]) b.disabled=false;
    }
  });
  select(active); byId("run").disabled=!supported;
})();
