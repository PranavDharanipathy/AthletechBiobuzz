# go.sh TAG args...   train.py until it is done; started again after a crash (the GPU is shared, memory runs out now and then)
cd "$(dirname "$0")/../.."
t=$1
for i in $(seq 40); do
  vision/.venv/Scripts/python.exe -I vision/train/train.py "$@" >> vision/data/train/$t.out 2>&1 && break
  sleep 6
done
tail -n 1 vision/data/train/$t.out
