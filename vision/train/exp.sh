# exp.sh NAME SEED [more args]   the round-3 experiments: 6000 steps from runs/base, one thing changed at a time
# a0 as before | a1 better real labels + judged look-alikes + a teacher that marks where unlabelled balls may be | a2 = a1 + maker: no balls under 9 px, toothed wheels, bits, lamps, unseeable balls left out
n=$1; s=$2; shift 2
[ -f vision/data/train/skip_${n}_$s ] && exit 0
T=vision/data/train/runs/r1/ema_15000.pt
old='render=.35,pano=.25,labelled=.1,looks=.05,scenes=.08,wild=.17'
new='render=.35,pano=.22,labelled2=.13,looks2=.08,scenes2=.05,wild=.17'
off='{"levels":0,"sigmas":0}'
case $n in
  a0) set -- --mix $old --maker "$off" "$@";;
  a1) set -- --mix $new --maker "$off" --teacher $T "$@";;
  a2) set -- --mix $new --maker '{"extras":0.25,"rmin":4.5}' --teacher $T "$@";;
  # glare round: from a1_s0, 30 % of the painted crops with glare (6 kinds), 20 % of their ordinary light with warm lamps; the rest as a1
  g1) t="${n}_s$s"; cd "$(dirname "$0")/../.."; bash vision/train/go.sh $t --steps 4000 --lr 5e-4 --init vision/data/train/runs/a1_s0/ema.pt --seed $s --chunk 16 --mix $new --teacher $T --maker '{"levels":0,"sigmas":0,"glare":0.3,"warm":0.2}' "$@"; exit;;
  # g1 + path-traced glare crops, less glare from the maker, half the step, and a1_s0's own maps as the target on every picture without glare
  g2) t="${n}_s$s"; cd "$(dirname "$0")/../.."; bash vision/train/go.sh $t --steps 3000 --lr 2.5e-4 --init vision/data/train/runs/a1_s0/ema.pt --keep vision/data/train/runs/a1_s0/ema.pt --shards crops-v1:.6+crops-glare:.4 --seed $s --chunk 16 --mix $new --teacher $T --maker '{"levels":0,"sigmas":0,"glare":0.2,"warm":0.1}' "$@"; exit;;
  # warm round: crops-v2 + glare crops, look-alikes and missed balls judged on training frames (labelled3 looks3), warm walls and pale balls in the maker
  g3) t="${n}_s$s"; cd "$(dirname "$0")/../.."; bash vision/train/go.sh $t --steps 5000 --lr 5e-4 --init vision/data/train/runs/a1_s0/ema.pt --shards crops-v2:.7+crops-glare:.3 --seed $s --chunk 16 --mix render=.33,pano=.22,labelled3=.15,looks3=.12,scenes3=.05,wild=.13 --teacher $T --maker '{"levels":0,"sigmas":0,"glare":0.15,"warm":0.25,"tan":0.25}' "$@"; exit;;
esac
bash "$(dirname "$0")/go.sh" ${n}_s$s --steps 6000 --lr 1e-3 --init vision/data/train/runs/base/ema.pt --seed $s --chunk 16 "$@"
