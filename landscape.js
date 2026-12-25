// Deterministic scenery. Only the light, mist and birds move.
function scenery(){
 let seed=72
 const random=()=> (seed=seed*16807%2147483647)/2147483647
 let layers=''
 for(let j=0;j<4;j++){
  const color=['#99dacc','#61c2b6','#239a93','#086865'][j]
  let d='',trees=''
  for(let x=0;x<=800;x+=4){
   const y=Math.round(112+j*22-78*Math.abs(x-400)/400+14*Math.sin(x/43+j*4)+6*Math.sin(x/16+j)+random()*5)
   d+='L'+x+' '+y
   if(j&&random()>.18){
    let h=Math.round((5+random()*10)*j*(.4+Math.abs(x-400)/340))
    trees+='<use href="#pine" transform="translate('+x+' '+(y+6)+') scale('+h/100+')"/>'
   }
  }
  layers+='<g fill="'+color+'"><path d="M0 210'+d+'V210Z"/>'+trees+'</g>'
 }
 return `<svg class="landscape" viewBox="0 0 800 210" aria-hidden="true">
 <defs>
 <path id="pine" d="M0 -100L-9 -71L-5 -73L-15 -49L-9 -52L-20 -24L-11 -28L-25 0H25L11 -28L20 -24L9 -52L15 -49L5 -73L9 -71Z"/>
 <radialGradient id="sky"><stop stop-color="#fff1af"/><stop offset=".46" stop-color="#b2f3df"/><stop offset="1" stop-color="#84e5db" stop-opacity="0"/></radialGradient>
 <linearGradient id="fog" x2="0" y2="1"><stop offset=".64" stop-color="#f5fbfa" stop-opacity="0"/><stop offset="1" stop-color="#f5fbfa"/></linearGradient>
 </defs>
 <ellipse cx="400" cy="101" rx="395" ry="112" fill="url(#sky)"/>
 <g fill="none" stroke="#fff" stroke-width="1.4" class="halo"><circle cx="400" cy="83" r="52"/><circle cx="400" cy="83" r="70" stroke-dasharray="2 6"/></g>
 <circle cx="400" cy="83" r="38" fill="#fffde6"/>
 <path class="birds" d="M460 44q6 -2 10 4q3 -7 10 -8M486 55q4 -2 7 3q2 -5 8 -6M452 60q4 -1 6 3q3 -5 7 -5" stroke="#297674" stroke-width="2" fill="none"/>
 ${layers}
 <path class="mist" d="M60 137Q320 126 725 135Q380 136 60 137M125 157Q380 148 610 152Z" fill="white" opacity=".55"/>
 <rect width="800" height="210" fill="url(#fog)"/></svg>`
}
export default {template:scenery()}
