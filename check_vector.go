package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
)

func main() {
	file, err := os.Open("models/cot_steering_vector.bin")
	if err != nil {
		fmt.Printf("Error opening file: %v\n", err)
		return
	}
	defer file.Close()

	// Count bytes
	stat, _ := file.Stat()
	bytes := stat.Size()
	if bytes%4 != 0 {
		fmt.Printf("File size %d not divisible by 4 (float32)\n", bytes)
		return
	}

	// Read all data
	data := make([]byte, bytes)
	_, err = file.Read(data)
	if err != nil {
		fmt.Printf("Error reading file: %v\n", err)
		return
	}

	// Convert to float32
	vectors := make([]float32, bytes/4)
	for i := 0; i < len(vectors); i++ {
		bits := binary.LittleEndian.Uint32(data[i*4 : (i+1)*4])
		vectors[i] = math.Float32frombits(bits)
	}

	if len(vectors) == 0 {
		fmt.Println("No vectors read")
		return
	}

	fmt.Printf("Shape: (%d,)\n", len(vectors))

	// Calculate stats
	var sum, sumSq, min, max float64
	min = float64(vectors[0])
	max = float64(vectors[0])

	for _, v := range vectors {
		fv := float64(v)
		sum += fv
		sumSq += fv * fv
		if fv < min {
			min = fv
		}
		if fv > max {
			max = fv
		}
	}

	n := float64(len(vectors))
	mean := sum / n
	std := sumSq/n - mean*mean
	if std < 0 {
		std = 0
	}
	std = math.Sqrt(std)
	norm := sumSq

	fmt.Printf("Mean: %.6f\n", mean)
	fmt.Printf("Std: %.6f\n", std)
	fmt.Printf("Norm: %.6f\n", math.Sqrt(norm))
	fmt.Printf("Min: %.6f\n", min)
	fmt.Printf("Max: %.6f\n", max)
}
