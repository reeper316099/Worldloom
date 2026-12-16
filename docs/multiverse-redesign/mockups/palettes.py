# Palettes for the 5 skins, dark and light. Contrast is computed here and the CSS is generated from the same data.
PAL = {
 'prime': {
  'dark':  dict(bg='#05060F', bg2='#0A0D1F', panel='#0F1330', panel2='#171C45', border='#2A3170', bstrong='#7A86D6', text='#EAF0FF', muted='#9AA6CC', primary='#7254FF', ptext='#B4A3FF', onp='#FFFFFF', secondary='#22D3EE', accent='#FF5CC8', star='#FFC857', focus='#22D3EE'),
  'light': dict(bg='#F3F4FF', bg2='#E6E8FB', panel='#FFFFFF', panel2='#EEF0FF', border='#C9CDEE', bstrong='#6A72B8', text='#12163A', muted='#4A5280', primary='#5B3FE0', ptext='#5B3FE0', onp='#FFFFFF', secondary='#0A7C99', accent='#C2278F', star='#8A5F00', focus='#5B3FE0'),
 },
 'noir': {
  'dark':  dict(bg='#07060A', bg2='#0D0B12', panel='#13101A', panel2='#1C1826', border='#3A2F4D', bstrong='#8E7EAD', text='#F2ECF8', muted='#A99FBA', primary='#FF2E93', ptext='#FF6FB5', onp='#12000A', secondary='#19E3E3', accent='#B58CFF', star='#FFD24A', focus='#19E3E3'),
  'light': dict(bg='#F6F1F7', bg2='#ECE3EE', panel='#FFFFFF', panel2='#F3EAF5', border='#D6C6DA', bstrong='#7A6786', text='#1A1020', muted='#5A4A66', primary='#B4005E', ptext='#B4005E', onp='#FFFFFF', secondary='#006B73', accent='#6B2FC4', star='#8A5F00', focus='#B4005E'),
 },
 'blueprint': {
  'dark':  dict(bg='#0A1A3A', bg2='#0C2148', panel='#0F2A5C', panel2='#14366F', border='#2F5BA8', bstrong='#86AEE8', text='#EAF3FF', muted='#B0C8EC', primary='#4DA3FF', ptext='#86C2FF', onp='#04122A', secondary='#7CF0D6', accent='#FFD36B', star='#FFD36B', focus='#FFD36B'),
  'light': dict(bg='#EAF2FF', bg2='#DCE9FB', panel='#FFFFFF', panel2='#F0F6FF', border='#B6CDF0', bstrong='#5F86C4', text='#0A1F4A', muted='#3C5688', primary='#0B57C7', ptext='#0B57C7', onp='#FFFFFF', secondary='#0A7A66', accent='#8A5F00', star='#8A5F00', focus='#0B57C7'),
 },
 'retro': {
  'dark':  dict(bg='#1B0F2E', bg2='#24133D', panel='#2E1A4D', panel2='#3A2262', border='#5E3F94', bstrong='#B293E8', text='#FFF1E0', muted='#D6BFE6', primary='#FF8A3D', ptext='#FFA45C', onp='#2A0F00', secondary='#5CE0D0', accent='#FF6B96', star='#FFD166', focus='#FFD166'),
  'light': dict(bg='#FFF1DC', bg2='#FBE3C0', panel='#FFFAF0', panel2='#FFEFD6', border='#E8CDA6', bstrong='#8D6A44', text='#3A1A0E', muted='#6E4A3A', primary='#B8480A', ptext='#A33D05', onp='#FFFFFF', secondary='#0B7D77', accent='#A3225E', star='#8A5F00', focus='#A33D05'),
 },
 'paper': {
  'dark':  dict(bg='#1E1812', bg2='#251D15', panel='#2A2218', panel2='#352B1F', border='#54442F', bstrong='#B39A74', text='#F6EBD9', muted='#CDB99E', primary='#F08A5D', ptext='#F4A07C', onp='#2A1206', secondary='#6CCBD9', accent='#C6A3F2', star='#FFD27A', focus='#FFD27A'),
  'light': dict(bg='#FFF6E6', bg2='#FBEBD0', panel='#FFFFFF', panel2='#FFF0D9', border='#E6D2B0', bstrong='#8A6F4A', text='#2B2118', muted='#6B5A48', primary='#C8402B', ptext='#B23A25', onp='#FFFFFF', secondary='#1F7A8C', accent='#7B4BB8', star='#8A5F00', focus='#B23A25'),
 },
}
def lum(h):
    h=h.lstrip('#'); r,g,b=[int(h[i:i+2],16)/255 for i in (0,2,4)]
    f=lambda c: c/12.92 if c<=.03928 else ((c+.055)/1.055)**2.4
    return .2126*f(r)+.7152*f(g)+.0722*f(b)
def cr(a,b):
    la,lb=lum(a),lum(b); hi,lo=max(la,lb),min(la,lb); return (hi+.05)/(lo+.05)
def mix(fg,bg,a):
    f=[int(fg.lstrip('#')[i:i+2],16) for i in (0,2,4)]; g=[int(bg.lstrip('#')[i:i+2],16) for i in (0,2,4)]
    return '#%02X%02X%02X'%tuple(round(a*x+(1-a)*y) for x,y in zip(f,g))
# (name, fg, bg, minimum)
def pairs(p):
    return [('text on bg','text','bg',4.5),('text on panel','text','panel',4.5),('text on panel-2','text','panel2',4.5),('muted on bg','muted','bg',4.5),('muted on panel','muted','panel',4.5),
            ('muted on panel-2','muted','panel2',4.5),('button text on primary','onp','primary',4.5),('primary text on panel','ptext','panel',4.5),('primary text on bg','ptext','bg',4.5),
            ('link on panel','secondary','panel',4.5),('star on panel','star','panel',4.5),('accent on panel','accent','panel',4.5),
            ('control edge on panel','bstrong','panel',3.0),('control edge on bg','bstrong','bg',3.0),('focus ring on bg','focus','bg',3.0),('focus ring on panel','focus','panel',3.0)]
if __name__=='__main__':
    worst={}; bad=0
    for sk,th in PAL.items():
        for t,p in th.items():
            for name,f,b,m in pairs(p):
                v=cr(p[f],p[b]); 
                if v<m: bad+=1; print('FAIL',sk,t,name,round(v,2),'<',m)
    print('failures',bad)
