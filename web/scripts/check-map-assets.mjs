import assert from 'node:assert/strict'
import {readFile,readdir,stat} from 'node:fs/promises'
import {createHash} from 'node:crypto'
import {gzipSync} from 'node:zlib'

const root=new URL('../',import.meta.url)
const dist=new URL('dist/assets/',root)
const entries=await readdir(dist)
const hash=b=>createHash('sha256').update(b).digest('hex')
for(const scope of ['world','china']){
 const names=entries.filter(n=>n.startsWith(scope+'-')&&n.endsWith('.json'))
 assert.equal(names.length,1,'expected one fingerprinted '+scope+' JSON asset')
 assert.equal(entries.filter(n=>n.startsWith(scope+'-')&&n.endsWith('.js')).length,0,'map data must not be executable JS')
 const source=await readFile(new URL('src/assets/geo/'+scope+'.json',root))
 const built=await readFile(new URL(names[0],dist))
 assert.equal(hash(built),hash(source),'map data differs from source')
 const geo=JSON.parse(source)
 assert.equal(geo.type,'FeatureCollection')
 assert.equal(geo.features.length,scope==='world'?217:34)
 if(scope==='world'){
  const polygons=geo.features.flatMap(f=>{
   assert.ok(['Polygon','MultiPolygon'].includes(f.geometry.type))
   return f.geometry.type==='Polygon'?[f.geometry.coordinates]:f.geometry.coordinates
  })
  const rings=polygons.flat()
  assert.equal(polygons.length,1083)
  assert.equal(rings.length,1086)
  assert.equal(rings.reduce((n,r)=>n+r.length,0),26273)
  for(const ring of rings){
   assert.ok(ring.length>=4)
   assert.ok(new Set(ring.map(c=>JSON.stringify(c))).size>=3,'degenerate ring')
   for(const point of ring)assert.ok(point.every(Number.isFinite))
  }
  assert.ok(source.length<=650000,'world map exceeds optimized data budget')
 }
 console.log(scope+' GeoJSON: '+built.length+' bytes; gzip '+gzipSync(built).length+' bytes; '+geo.features.length+' features')
}
const mapJS=entries.filter(n=>/^AnalyticsAccessMap-.*\.js$/.test(n))
assert.equal(mapJS.length,1)
for(const name of mapJS){
 const bytes=(await stat(new URL(name,dist))).size
 assert.ok(bytes<=250000,'map component JS exceeds 250 kB')
 console.log(name+': '+bytes+' bytes')
}
